/*
Package texttable provides functions for handling outputting a text based table.
*/
package texttable

import (
	"fmt"
	"io"
	"os"
	"reflect"
	"slices"
	"strings"
	"text/tabwriter"
)

const (
	tableFlags    = 0
	tableMinWidth = 0
	tablePadChar  = ' '
	tablePadding  = 2
	tableTabWidth = 8
)

// Table is a generic struct for representing a table with a slice of rows.
type Table[R any] struct {
	Rows []R
}

// Append adds a new row to existing rows in a table.
func (t *Table[R]) Append(r R) {
	t.Rows = append(t.Rows, r)
}

// Write the table, with its headers row to an io.Writer. If no io.Writer is provided, it defaults to os.Stdout.
func (t *Table[R]) Write(w ...io.Writer) {
	t.write(true, w...)
}

// WriteNoHeaders writes the table data without its headers row to an io.Writer.
// If no io.Writer is provided, it defaults to os.Stdout.
func (t *Table[R]) WriteNoHeaders(w ...io.Writer) {
	t.write(false, w...)
}

// column describes a table column: the index path of its struct field, its title, and whether it can be omitted.
type column struct {
	index     []int
	title     string
	omitEmpty bool
}

// columns returns the table's columns from the exported struct fields of the row type that have a `title` tag.
// The row type can be a struct or a pointer to a struct, and fields of embedded structs are included.
func columns(rowType reflect.Type) []column {
	if rowType.Kind() == reflect.Pointer {
		rowType = rowType.Elem()
	}

	if rowType.Kind() != reflect.Struct {
		return nil
	}

	var cols []column

	for _, structField := range reflect.VisibleFields(rowType) {
		tag, ok := structField.Tag.Lookup("title")
		if !ok || structField.Anonymous || !structField.IsExported() {
			continue
		}

		title, option, _ := strings.Cut(tag, ",")
		cols = append(cols, column{index: structField.Index, title: title, omitEmpty: option == "omitempty"})
	}

	return cols
}

// field returns the value of a column's field in a row, following pointers, or an invalid value if there is none.
func field(row reflect.Value, col column) reflect.Value {
	value, err := row.FieldByIndexErr(col.index)
	if err != nil {
		return reflect.Value{}
	}

	return reflect.Indirect(value)
}

// cell returns the text to display for a column in a row.
func cell(row reflect.Value, col column) string {
	value := field(row, col)
	if !value.IsValid() {
		return ""
	}

	return fmt.Sprint(value.Interface())
}

// isEmptyColumn reports whether a column's field has its zero value in every row.
func isEmptyColumn(rows []reflect.Value, col column) bool {
	for _, row := range rows {
		value := field(row, col)
		if value.IsValid() && !value.IsZero() {
			return false
		}
	}

	return true
}

// rowValues returns the struct values of the rows, following pointers and skipping nil rows.
func rowValues[R any](rows []R) []reflect.Value {
	values := make([]reflect.Value, 0, len(rows))

	for _, row := range rows {
		value := reflect.Indirect(reflect.ValueOf(row))
		if value.IsValid() {
			values = append(values, value)
		}
	}

	return values
}

// Write the table to an io.Writer. If no io.Writer is provided, it defaults to os.Stdout.
// The headers bool defines if the table headers row is included in the output or not.
// Columns tagged with `omitempty` are left out when they are empty in every row, and nil rows are skipped.
func (t *Table[R]) write(headers bool, w ...io.Writer) {
	// Use reflection on the row type to determine what columns are in the table.
	cols := columns(reflect.TypeFor[R]())
	rows := rowValues(t.Rows)

	if len(cols) == 0 || len(rows) == 0 {
		return
	}

	// Omit any column with the `omitempty` tag that has no value set in any of its rows.
	cols = slices.DeleteFunc(cols, func(col column) bool {
		return col.omitEmpty && isEmptyColumn(rows, col)
	})

	// Set where to output to.
	out := io.Writer(os.Stdout)
	if len(w) > 0 {
		out = w[0]
	}

	// Create a tab writer to display the table. Each row needs to consist of tab separated strings.
	writer := tabwriter.NewWriter(out, tableMinWidth, tableTabWidth, tablePadding, tablePadChar, tableFlags)

	line := make([]string, len(cols))

	if headers {
		// Add the title row of the table.
		for i, col := range cols {
			line[i] = col.title
		}

		fmt.Fprintln(writer, strings.Join(line, "\t"))
	}

	// Add the table rows.
	for _, row := range rows {
		for i, col := range cols {
			line[i] = cell(row, col)
		}

		fmt.Fprintln(writer, strings.Join(line, "\t"))
	}

	// Display the table.
	err := writer.Flush()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}
