package environment

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
)

// Load sets the fields of the struct that target points to from environment variables. The `env` tag names a
// field's variable, and `env:"NAME,required"` rejects a missing or empty one. Other unset variables leave the
// field unchanged. The returned error lists every invalid variable, without its value.
func Load(target any) error {
	pointer := reflect.ValueOf(target)
	if pointer.Kind() != reflect.Pointer || pointer.IsNil() || pointer.Elem().Kind() != reflect.Struct {
		return fmt.Errorf("environment: target must be a pointer to a struct, got %T", target)
	}

	var problems []error
	config := pointer.Elem()
	for i := range config.NumField() {
		name, option, _ := strings.Cut(config.Type().Field(i).Tag.Get("env"), ",")
		if name == "" {
			continue
		}
		value := os.Getenv(name)
		if value == "" {
			if option == "required" {
				problems = append(problems, fmt.Errorf("%s is required", name))
			}
			continue
		}
		if err := set(config.Field(i), value); err != nil {
			problems = append(problems, fmt.Errorf("%s %w", name, err))
		}
	}
	return errors.Join(problems...)
}

func set(field reflect.Value, value string) error {
	switch field.Kind() {
	case reflect.Pointer:
		// A pointer tells an unset variable (nil) apart from a zero value.
		target := reflect.New(field.Type().Elem())
		if err := set(target.Elem(), value); err != nil {
			return err
		}
		field.Set(target)
	case reflect.String:
		field.SetString(value)
	case reflect.Int:
		number, err := strconv.Atoi(value)
		if err != nil {
			return errors.New("must be an integer")
		}
		field.SetInt(int64(number))
	case reflect.Uint64:
		number, err := strconv.ParseUint(value, 10, 64)
		if err != nil {
			return errors.New("must be a non-negative integer")
		}
		field.SetUint(number)
	case reflect.Bool:
		boolean, err := strconv.ParseBool(value)
		if err != nil {
			return errors.New("must be true or false")
		}
		field.SetBool(boolean)
	default:
		return fmt.Errorf("has unsupported type %s", field.Type())
	}
	return nil
}
