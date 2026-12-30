package texttable_test

import (
	"bytes"
	"testing"

	"github.com/jim-barber-he/go/texttable"
)

type Row struct {
	Name  string `title:"NAME"`
	Value string `title:"VALUE"`
}

func TestAppend(t *testing.T) {
	t.Parallel()

	t.Run("Append", func(t *testing.T) {
		t.Parallel()

		tbl := texttable.Table[*Row]{
			Rows: []*Row{
				{Name: "a", Value: "x"},
				{Name: "b", Value: "y"},
			},
		}
		tbl.Append(&Row{Name: "c", Value: "z"})

		expectedLen := 3
		if len(tbl.Rows) != expectedLen {
			t.Errorf("Append() failed, expected %d, got %d", expectedLen, len(tbl.Rows))
		}

		var buf bytes.Buffer
		tbl.Write(&buf)
		table := buf.String()

		expected := "NAME  VALUE\na     x\nb     y\nc     z\n"
		if table != expected {
			t.Errorf("Append() failed, expected %s, got %s", expected, table)
		}
	})
}

func TestWrite(t *testing.T) {
	t.Parallel()

	t.Run("Write", func(t *testing.T) {
		t.Parallel()

		tbl := texttable.Table[*Row]{
			Rows: []*Row{
				{Name: "a", Value: "x"},
				{Name: "b", Value: "y"},
			},
		}

		var buf bytes.Buffer
		tbl.Write(&buf)
		table := buf.String()

		expected := "NAME  VALUE\na     x\nb     y\n"
		if table != expected {
			t.Errorf("Append() failed, expected %s, got %s", expected, table)
		}
	})
}

func TestWriteNoHeaders(t *testing.T) {
	t.Parallel()

	t.Run("WriteNoHeader", func(t *testing.T) {
		t.Parallel()

		tbl := texttable.Table[*Row]{
			Rows: []*Row{
				{Name: "a", Value: "x"},
				{Name: "b", Value: "y"},
			},
		}

		var buf bytes.Buffer
		tbl.WriteNoHeaders(&buf)
		table := buf.String()

		expected := "a  x\nb  y\n"
		if table != expected {
			t.Errorf("Append() failed, expected %s, got %s", expected, table)
		}
	})
}

type IntRow struct {
	Name     string `title:"NAME"`
	Restarts int    `title:"RESTARTS"`
}

type BaseRow struct {
	Name string `title:"NAME"`
}

type EmbeddedRow struct {
	BaseRow

	Age string `title:"AGE"`
}

type UntaggedRow struct {
	Name  string `title:"NAME"`
	Extra string
}

type OmitRow struct {
	Name string `title:"NAME"`
	Note string `title:"NOTE,omitempty"`
}

func TestWriteRowTypes(t *testing.T) {
	t.Parallel()

	t.Run("value rows", func(t *testing.T) {
		t.Parallel()

		tbl := texttable.Table[Row]{Rows: []Row{{Name: "a", Value: "x"}}}

		var buf bytes.Buffer
		tbl.Write(&buf)

		expected := "NAME  VALUE\na     x\n"
		if buf.String() != expected {
			t.Errorf("expected %q, got %q", expected, buf.String())
		}
	})

	t.Run("non-string field", func(t *testing.T) {
		t.Parallel()

		tbl := texttable.Table[*IntRow]{Rows: []*IntRow{{Name: "a", Restarts: 3}}}

		var buf bytes.Buffer
		tbl.Write(&buf)

		expected := "NAME  RESTARTS\na     3\n"
		if buf.String() != expected {
			t.Errorf("expected %q, got %q", expected, buf.String())
		}
	})

	t.Run("embedded struct", func(t *testing.T) {
		t.Parallel()

		tbl := texttable.Table[*EmbeddedRow]{Rows: []*EmbeddedRow{{Name: "a", Age: "1d"}}}

		var buf bytes.Buffer
		tbl.Write(&buf)

		expected := "NAME  AGE\na     1d\n"
		if buf.String() != expected {
			t.Errorf("expected %q, got %q", expected, buf.String())
		}
	})

	t.Run("field without title is skipped", func(t *testing.T) {
		t.Parallel()

		tbl := texttable.Table[*UntaggedRow]{Rows: []*UntaggedRow{{Name: "a", Extra: "x"}}}

		var buf bytes.Buffer
		tbl.Write(&buf)

		expected := "NAME\na\n"
		if buf.String() != expected {
			t.Errorf("expected %q, got %q", expected, buf.String())
		}
	})

	t.Run("nil rows are skipped", func(t *testing.T) {
		t.Parallel()

		tbl := texttable.Table[*Row]{Rows: []*Row{{Name: "a", Value: "x"}, nil}}

		var buf bytes.Buffer
		tbl.Write(&buf)

		expected := "NAME  VALUE\na     x\n"
		if buf.String() != expected {
			t.Errorf("expected %q, got %q", expected, buf.String())
		}
	})

	t.Run("omitempty column", func(t *testing.T) {
		t.Parallel()

		empty := texttable.Table[*OmitRow]{Rows: []*OmitRow{{Name: "a"}}}
		used := texttable.Table[*OmitRow]{Rows: []*OmitRow{{Name: "a"}, {Name: "b", Note: "n"}}}

		var buf bytes.Buffer
		empty.Write(&buf)
		used.Write(&buf)

		expected := "NAME\na\nNAME  NOTE\na     \nb     n\n"
		if buf.String() != expected {
			t.Errorf("expected %q, got %q", expected, buf.String())
		}
	})
}
