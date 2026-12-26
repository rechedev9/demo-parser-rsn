package sendtablescs2

import (
	"strings"
)

type fieldIndex struct {
	index int
	field *field
}

type serializer struct {
	name            string
	version         int32
	fields          []*field
	fieldIndexes    map[string]*fieldIndex
	fieldNameChecks map[string]bool
}

func newSerializer(name string, version int32) *serializer {
	return &serializer{
		name:            name,
		version:         version,
		fields:          []*field{},
		fieldIndexes:    make(map[string]*fieldIndex),
		fieldNameChecks: make(map[string]bool),
	}
}

func (s *serializer) getNameForFieldPath(fp *fieldPath, pos int) []string {
	return s.fields[fp.path[pos]].getNameForFieldPath(fp, pos+1)
}

// getDecoderAndCollection returns the decoder for a field path and whether the path is a
// variable-length collection, whose update changes the length of its fieldState.
func (s *serializer) getDecoderAndCollection(fp *fieldPath) (fieldDecoder, bool) {
	for pos := 0; ; {
		f := s.fields[fp.path[pos]]
		pos++

		switch f.model {
		case fieldModelFixedTable:
			if fp.last == pos-1 {
				return f.baseDecoder, false // base decoder but fixed, no fieldState update
			}

			s = f.serializer

		case fieldModelVariableArray:
			if fp.last == pos {
				return f.childDecoder, false
			}

			return f.baseDecoder, true

		case fieldModelVariableTable:
			if fp.last <= pos {
				return f.baseDecoder, true
			}

			s = f.serializer
			pos++

		default:
			return f.decoder, false
		}
	}
}

func (s *serializer) getFieldPathForName(fp *fieldPath, name string) bool {
	if s.fieldIndexes[name] != nil {
		fp.path[fp.last] = s.fieldIndexes[name].index
		return true
	}

	dotIndex := strings.Index(name, ".")
	if dotIndex != -1 {
		nameBeforeDot := name[:dotIndex]
		if s.fieldIndexes[nameBeforeDot] != nil {
			fp.path[fp.last] = s.fieldIndexes[nameBeforeDot].index
			fp.last++
			f := s.fieldIndexes[nameBeforeDot].field
			return f.getFieldPathForName(fp, name[len(f.varName)+1:])
		}
	}

	return false
}

func (s *serializer) getFieldPaths(fp *fieldPath, state *fieldState) []*fieldPath {
	results := make([]*fieldPath, 0, 4)

	for i, f := range s.fields {
		fp.path[fp.last] = i
		results = append(results, f.getFieldPaths(fp, state)...)
	}

	return results
}

func (s *serializer) addField(f *field) {
	newFieldIndex := len(s.fields)
	s.fields = append(s.fields, f)

	s.fieldIndexes[f.varName] = &fieldIndex{
		index: newFieldIndex,
		field: f,
	}
}

func (s *serializer) checkFieldName(name string) bool {
	ok, exists := s.fieldNameChecks[name]
	if !exists {
		ok = s.getFieldPathForName(newFieldPath(), name)
		s.fieldNameChecks[name] = ok
	}

	return ok
}
