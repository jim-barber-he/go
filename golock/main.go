/*
golock uses a central Redis server to globally coordinate the running of a job across a distributed system.
This is useful where you only want a job to run once, but want to schedule it on multiple servers for redundancy.

Also by only allowing one job to run at a time, it can stop jobs that are scheduled to frequently run, from overlapping
themselves.

It is a cronlock replacement, based on https://github.com/kvz/cronlock
It creates locks with the same names as cronlock does, and uses many of the same environment variables.
*/
package main

import (
	"context"
	"crypto/md5" //nolint:gosec // We are using this to generate a hash for a redis key name, not for security.
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jim-barber-he/go/util"
	redis "github.com/redis/go-redis/v9"
)

// Default Values.
const (
	defLockHost              string = "localhost"
	defLockPort              int    = 6379
	defLockDB                int    = 0
	defLockShowKey           bool   = false
	defLockTLS               bool   = false
	defLockTLSSkipVerify     bool   = false
	defLockRedisTimeout      int    = 30
	defLockReconnectAttempts int    = 5
	defLockReconnectBackoff  int    = 5
	defLockGrace             int    = 40
	defLockRelease           int    = 86400
	defLockPrefix            string = "cronlock."
	defLockReset             string = "no"
	defLockTimeout           int    = 0
)

// Environment Variables.
const (
	envLockHost              = "CRONLOCK_HOST"
	envLockPort              = "CRONLOCK_PORT"
	envLockDB                = "CRONLOCK_DB"
	envLockShowKey           = "CRONLOCK_SHOW_KEY"
	envLockTLS               = "CRONLOCK_TLS"
	envLockTLSSkipVerify     = "CRONLOCK_TLS_SKIP_VERIFY"
	envLockRedisTimeout      = "CRONLOCK_REDIS_TIMEOUT"
	envLockReconnectAttempts = "CRONLOCK_RECONNECT_ATTEMPTS"
	envLockReconnectBackoff  = "CRONLOCK_RECONNECT_BACKOFF"
	envLockGrace             = "CRONLOCK_GRACE"
	envLockRelease           = "CRONLOCK_RELEASE"
	envLockPrefix            = "CRONLOCK_PREFIX"
	envLockKey               = "CRONLOCK_KEY"
	envLockReset             = "CRONLOCK_RESET"
	envLockTimeout           = "CRONLOCK_TIMEOUT"
	envLockVerbose           = "CRONLOCK_VERBOSE"
)

// yes is the value of a yes/no environment variable that turns it on.
const yes = "yes"

// Exit codes.
// An exit code less than 200 means a lock was acquired and is the exit code of the command that was run.
const (
	exitSuccess int = 200 // Success. Delete succeeded OR lock not acquired, but normal execution.
	exitFailure int = 201 // Failure. Error encountered.
	exitTimeout int = 202 // Failure. Lock timed out.
)

var errRedisPing = errors.New("could not ping Redis")

func newRedisPingError(response string) error {
	return fmt.Errorf("%w: %s", errRedisPing, response)
}

// getRedisKey returns the name of the Redis key to use for the lock.
// If not set via the environment, then one is calculated based on the MD5 hash of the command and its arguments.
func getRedisKey(lockPrefix, command string) string {
	redisKey := os.Getenv(envLockKey)
	if redisKey == "" {
		hash := md5.Sum([]byte(command)) //nolint:gosec // Hash for a redis key name, not for security.
		redisKey = hex.EncodeToString(hash[:])
	}

	return lockPrefix + redisKey
}

// getRedisOptions returns a redis.Options struct with the values set from the environment variables.
func getRedisOptions() *redis.Options {
	redisReconnectBackoff := time.Second * time.Duration(
		util.GetEnvInt(envLockReconnectBackoff, defLockReconnectBackoff),
	)

	opts := &redis.Options{
		Addr: fmt.Sprintf(
			"%s:%d", util.GetEnv(envLockHost, defLockHost), util.GetEnvInt(envLockPort, defLockPort),
		),
		DB:              util.GetEnvInt(envLockDB, defLockDB),
		DialTimeout:     time.Second * time.Duration(util.GetEnvInt(envLockRedisTimeout, defLockRedisTimeout)),
		MaxRetries:      util.GetEnvInt(envLockReconnectAttempts, defLockReconnectAttempts),
		MaxRetryBackoff: redisReconnectBackoff,
		MinRetryBackoff: redisReconnectBackoff,
	}
	if auth := os.Getenv("CRONLOCK_AUTH"); auth != "" {
		opts.Password = auth
	}

	if tlsEnabled := util.GetEnvBool(envLockTLS, defLockTLS); tlsEnabled {
		skipVerify := util.GetEnvBool(envLockTLSSkipVerify, defLockTLSSkipVerify)
		opts.TLSConfig = &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: skipVerify, //nolint:gosec // Set by CRONLOCK_TLS_SKIP_VERIFY.
		}
	}

	return opts
}

// redisConnect connects to a Redis server with the supplied options and returns a client.
func redisConnect(ctx context.Context, connOpts *redis.Options) (*redis.Client, error) {
	slog.Debug("Connecting to Redis", "addr", connOpts.Addr)

	rdb := redis.NewClient(connOpts)

	response, err := rdb.Ping(ctx).Result()
	switch {
	case err != nil:
		return nil, err //nolint:wrapcheck // The caller logs it as a connection failure.
	case response != "PONG":
		return nil, newRedisPingError(response)
	}

	return rdb, nil
}

// resetKey will remove the supplied key from Redis if envLockReset is set to "yes".
// Will return 0 if envLockReset is not "yes".
func resetKey(ctx context.Context, rdb *redis.Client, redisKey string) int {
	reset := util.GetEnv(envLockReset, defLockReset)
	if reset == yes {
		slog.Debug("Removing lock", "key", redisKey)

		removed, err := rdb.Del(ctx, redisKey).Result()
		if err != nil {
			slog.Error("Failed to remove lock", "key", redisKey, "error", err)

			return exitFailure
		}

		if removed == 0 || removed == 1 {
			return exitSuccess
		}

		slog.Error("Unable to remove lock", "key", redisKey)

		return exitFailure
	}

	return 0
}

// notifySignals returns a context that is cancelled with a util.SignalError when golock receives SIGHUP, SIGINT or
// SIGTERM, and a function to stop listening for them.
func notifySignals() (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(context.Background())

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		select {
		case sig := <-sigChan:
			sysSig, ok := sig.(syscall.Signal)
			if !ok {
				sysSig = syscall.SIGTERM
			}

			cancel(util.SignalError{Signal: sysSig})
		case <-ctx.Done():
		}
	}()

	return ctx, func() {
		signal.Stop(sigChan)
		cancel(nil)
	}
}

// run takes the lock, runs the command while holding it, and then sets the lock to expire after the grace period.
// It returns the exit code for golock.
func run() int {
	ctx, stop := notifySignals()
	defer stop()

	// Make sure a command to run has been passed, unless resetting a lock named by CRONLOCK_KEY.
	resettingNamedKey := util.GetEnv(envLockReset, defLockReset) == yes && os.Getenv(envLockKey) != ""
	if len(os.Args) < 2 && !resettingNamedKey {
		slog.Error("usage: golock COMMAND [ARGS...]")

		return exitFailure
	}

	// Connect to Redis.
	rdb, err := redisConnect(ctx, getRedisOptions())
	if err != nil {
		slog.Error("Failed to connect to Redis", "error", err)

		return exitFailure
	}

	defer func() {
		err := rdb.Close()
		if err != nil {
			slog.Error("Failed to close the Redis connection", "error", err)
		}
	}()

	// Command to run and its arguments represented as a string.
	command := strings.Join(os.Args[1:], " ")

	// The key to use in Redis.
	redisKey := getRedisKey(util.GetEnv(envLockPrefix, defLockPrefix), command)

	// If envLockReset is true, this will remove redisKey from Redis and return a 2xx code.
	if ret := resetKey(ctx, rdb, redisKey); ret != 0 {
		return ret
	}

	// Control how long the lock is held for.
	lockGrace := util.GetEnvInt(envLockGrace, defLockGrace)
	lockRelease := util.GetEnvInt(envLockRelease, defLockRelease)

	// Times that the lock will be completed.
	// expireAtMax is used when the lock is acquired to set the longest time we want to keep it for.
	// expireAtMin is used after the command has completed to expire the lock, but it will only expire after it has
	// persisted long enough for the minimum grace period to have passed.
	expireAtMax := time.Now().UTC().Unix() + int64(lockRelease) + 1
	expireAtMin := time.Now().UTC().Unix() + int64(lockGrace) + 1

	if ret := acquireLock(ctx, rdb, redisKey, expireAtMax, lockRelease); ret != 0 {
		return ret
	}

	exitCode := runCommand(ctx, command)

	// The context may have been cancelled by a signal, but the lock still needs updating.
	releaseLock(context.WithoutCancel(ctx), rdb, redisKey, expireAtMin)

	return exitCode
}

// acquireLock tries to take the lock, holding it until expireAtMax at the latest.
// It returns 0 if the lock was acquired, or otherwise the exit code for golock.
func acquireLock(ctx context.Context, rdb *redis.Client, redisKey string, expireAtMax int64, lockRelease int) int {
	// Determine if we should show the name of the Redis key being used.
	if util.GetEnvBool(envLockShowKey, defLockShowKey) {
		slog.Info("Acquiring lock", "key", redisKey)
	} else {
		slog.Debug("Acquiring lock", "key", redisKey)
	}

	// redis.Nil means the key already exists, so the lock is held.
	acquired, err := rdb.SetArgs(ctx, redisKey, expireAtMax, redis.SetArgs{
		Mode: "NX",
		TTL:  time.Duration(lockRelease) * time.Second,
	}).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		slog.Error("Failed to acquire lock", "key", redisKey, "error", err)

		return exitFailure
	}

	if acquired == "OK" {
		slog.Debug("Lock acquired", "key", redisKey)

		return 0
	}

	return checkExistingLock(ctx, rdb, redisKey, expireAtMax)
}

// checkExistingLock handles a lock that is already held, taking it over if it has expired.
// It returns 0 if the lock was taken over, or otherwise the exit code for golock.
// As with cronlock, a key that has disappeared in the meantime (redis.Nil) is treated as having expired long ago.
func checkExistingLock(ctx context.Context, rdb *redis.Client, redisKey string, expireAtMax int64) int {
	expiresAt, err := rdb.Get(ctx, redisKey).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		slog.Error("Failed to get the lock expiration time", "key", redisKey, "error", err)

		return exitFailure
	}

	expiresIn, _ := strconv.Atoi(expiresAt)
	expiresIn -= int(time.Now().UTC().Unix())

	switch {
	case expiresIn > 0:
		slog.Debug("Lock acquired by another process", "key", redisKey,
			"expiresIn", time.Duration(expiresIn)*time.Second)

		return exitSuccess
	case expiresIn == 0:
		slog.Debug("Lock acquired by another process but expiring now", "key", redisKey)

		return exitSuccess
	default:
		slog.Debug("Lock acquired by another process but expired", "key", redisKey, "expiredAgo",
			time.Duration(-expiresIn)*time.Second)
	}

	// Handle expired locks that were not cleaned up properly or not cleaned up yet because the golock that
	// requested it is still running.
	// Try to acquire a lock again, confirming that no other running golock beats us to it.
	reacquire, err := rdb.SetArgs(ctx, redisKey, expireAtMax, redis.SetArgs{
		Get:     true,
		KeepTTL: true,
	}).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		slog.Error("Failed to acquire lock", "key", redisKey, "error", err)

		return exitFailure
	}

	expiresIn, _ = strconv.Atoi(reacquire)
	expiresIn -= int(time.Now().UTC().Unix())

	if expiresIn > 0 {
		slog.Debug("Lock was just now acquired by a different process", "key", redisKey,
			"expiresIn", time.Duration(expiresIn)*time.Second)

		return exitSuccess
	}

	return 0
}

// runCommand runs the command with an optional timeout, and returns its exit code.
func runCommand(ctx context.Context, command string) int {
	timeout := util.GetEnvInt(envLockTimeout, defLockTimeout)
	exitCode, err := util.RunWithTimeout(ctx, timeout, os.Args[1], os.Args[2:]...)

	if timeout > 0 && exitCode == util.ExitCodeProcessKilled {
		slog.Error("Emergency: had to kill the command after its timeout", "command", command,
			"timeout", time.Duration(timeout)*time.Second)

		exitCode = exitTimeout
	}
	// Show any errors from trying to run the command that weren't from the command itself.
	if _, ok := errors.AsType[*exec.ExitError](err); err != nil && !ok {
		slog.Error("Failed to run the command", "command", command, "error", err)
	}

	if ctx.Err() != nil {
		slog.Warn("Command stopped", "command", command, "cause", context.Cause(ctx))
	}

	return exitCode
}

// releaseLock sets the lock to expire at expireAtMin, which is once the minimum grace period has passed.
func releaseLock(ctx context.Context, rdb *redis.Client, redisKey string, expireAtMin int64) {
	// Set the value of the key to the timestamp defined by the minimum grace period.
	// This is for the benefit of other instances of golock trying to acquire a lock and being able to say when the
	// current one is expiring.
	slog.Debug("Lock set minimum grace period", "key", redisKey, "expireAt", expireAtMin)
	_, _ = rdb.SetArgs(ctx, redisKey, expireAtMin, redis.SetArgs{
		Get:     true,
		KeepTTL: true,
	}).Result()

	// Set the key to expire after the minimum grace period has passed.
	slog.Debug("Lock set to expire", "key", redisKey, "expireAt", expireAtMin)
	_ = rdb.ExpireAt(ctx, redisKey, time.Unix(expireAtMin, 0))
}

func main() {
	if os.Getenv(envLockVerbose) == yes {
		slog.SetLogLoggerLevel(slog.LevelDebug)
	}

	exitCode := run()
	os.Exit(exitCode)
}
