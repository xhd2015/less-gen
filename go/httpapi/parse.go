package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"
)

type bodySource struct {
	req          Request
	read         bool
	data         []byte
	readErr      error
	fieldsLoaded bool
	fields       map[string]json.RawMessage
	fieldsErr    error
}

func (b *bodySource) Bytes() ([]byte, error) {
	if !b.read {
		b.read = true
		b.data, b.readErr = b.req.Body()
	}
	if b.readErr != nil {
		return nil, &BindError{Field: "body", Err: b.readErr}
	}
	return b.data, nil
}

func (b *bodySource) Field(name string) (json.RawMessage, bool, error) {
	if !b.fieldsLoaded {
		b.fieldsLoaded = true
		data, err := b.Bytes()
		if err != nil {
			b.fieldsErr = err
		} else {
			trimmed := bytes.TrimSpace(data)
			if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
				var fields map[string]json.RawMessage
				if err := json.Unmarshal(trimmed, &fields); err != nil {
					b.fieldsErr = &BindError{Field: "body", Err: err}
				} else {
					b.fields = fields
				}
			}
		}
	}
	if b.fieldsErr != nil {
		return nil, false, b.fieldsErr
	}
	raw, ok := b.fields[name]
	return raw, ok, nil
}

func parseRequestStruct(req Request, body *bodySource, out reflect.Value) error {
	data, err := body.Bytes()
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(data)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.UseNumber()
		if err := dec.Decode(out.Interface()); err != nil && err != io.EOF {
			return &BindError{Field: "body", Err: err}
		}
	}
	if out.Elem().Kind() != reflect.Struct {
		return fmt.Errorf("httpapi: request type %s is not a struct", out.Type())
	}
	return applyPathQuery(req, out.Elem())
}

func applyPathQuery(req Request, elem reflect.Value) error {
	elemType := elem.Type()
	for i := 0; i < elemType.NumField(); i++ {
		field := elemType.Field(i)
		if !field.IsExported() {
			continue
		}
		name, ok := jsonFieldName(field)
		if !ok {
			continue
		}
		value, found := req.PathParam(name)
		if !found {
			value, found = req.QueryParam(name)
		}
		if !found {
			continue
		}
		if err := setScalarFromString(elem.Field(i), value); err != nil {
			return &BindError{Field: name, Err: err}
		}
	}
	return nil
}

func jsonFieldName(field reflect.StructField) (string, bool) {
	tag := field.Tag.Get("json")
	if tag == "-" {
		return "", false
	}
	if idx := strings.IndexByte(tag, ','); idx >= 0 {
		tag = tag[:idx]
	}
	if tag == "" {
		return field.Name, true
	}
	return tag, true
}

func parseScalar(req Request, body *bodySource, field string, typ reflect.Type) (reflect.Value, error) {
	if raw, ok := req.PathParam(field); ok {
		return scalarFromString(typ, raw, field)
	}
	if raw, ok := req.QueryParam(field); ok {
		return scalarFromString(typ, raw, field)
	}
	raw, ok, err := body.Field(field)
	if err != nil {
		return reflect.Value{}, err
	}
	if !ok {
		return reflect.Value{}, &BindError{Field: field, Err: fmt.Errorf("missing required field")}
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return reflect.Value{}, &BindError{Field: field, Err: fmt.Errorf("value is null")}
	}
	value := reflect.New(typ)
	if err := json.Unmarshal(raw, value.Interface()); err != nil {
		return reflect.Value{}, &BindError{Field: field, Err: err}
	}
	return value.Elem(), nil
}

func scalarFromString(typ reflect.Type, raw, field string) (reflect.Value, error) {
	value := reflect.New(typ).Elem()
	if err := setScalarFromString(value, raw); err != nil {
		return reflect.Value{}, &BindError{Field: field, Err: err}
	}
	return value, nil
}

func setScalarFromString(value reflect.Value, raw string) error {
	if value.Kind() == reflect.Ptr {
		if value.IsNil() {
			value.Set(reflect.New(value.Type().Elem()))
		}
		return setScalarFromString(value.Elem(), raw)
	}
	switch value.Kind() {
	case reflect.String:
		value.SetString(raw)
		return nil
	case reflect.Bool:
		v, err := strconv.ParseBool(raw)
		if err != nil {
			return err
		}
		value.SetBool(v)
		return nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v, err := strconv.ParseInt(raw, 10, value.Type().Bits())
		if err != nil {
			return err
		}
		value.SetInt(v)
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		v, err := strconv.ParseUint(raw, 10, value.Type().Bits())
		if err != nil {
			return err
		}
		value.SetUint(v)
		return nil
	case reflect.Float32, reflect.Float64:
		v, err := strconv.ParseFloat(raw, value.Type().Bits())
		if err != nil {
			return err
		}
		value.SetFloat(v)
		return nil
	}
	return fmt.Errorf("unsupported scalar type %s", value.Type())
}
