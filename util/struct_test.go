package util

import (
	"reflect"
	"testing"
)

type walkRecord struct {
	Active bool
	ID     *int64
	Detail struct{ Name string }
	Next   *walkRecord
	hidden int
}

func walkSample() *walkRecord {
	id := int64(1024)
	r := &walkRecord{Active: true, ID: &id, Next: &walkRecord{}, hidden: 1}
	r.Detail.Name = "root"
	r.Next.Detail.Name = "child"
	r.Next.Next = r
	return r
}

func TestForStructTraversal(t *testing.T) {
	type field struct {
		name  string
		value interface{}
	}
	var got []field
	ForStruct(walkSample(), func(name string, value interface{}) {
		got = append(got, field{name, value})
	})
	want := []field{
		{"Active", true}, {"ID", int64(1024)}, {"Detail.Name", "root"},
		{"Next.Active", false}, {"Next.Detail.Name", "child"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestForStructInvalidInput(t *testing.T) {
	for _, input := range []interface{}{nil, (*walkRecord)(nil), walkRecord{}, new(int)} {
		ForStruct(input, func(name string, _ interface{}) {
			t.Errorf("unexpected field %q for %T", name, input)
		})
	}
}

func BenchmarkForStruct(b *testing.B) {
	r := walkSample()
	count := 0
	visit := func(string, interface{}) { count++ }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ForStruct(r, visit)
	}
	if count != 5*b.N {
		b.Fatalf("visited %d fields, want %d", count, 5*b.N)
	}
}
