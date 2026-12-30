package validate

import (
	"errors"
	"reflect"
	"strings"

	"github.com/go-playground/locales/zh"
	ut "github.com/go-playground/universal-translator"
	"github.com/go-playground/validator/v10"
	zhtrans "github.com/go-playground/validator/v10/translations/zh"
)

var (
	check      = validator.New(validator.WithRequiredStructEnabled())
	translator = ut.New(zh.New()).GetFallback()
	errInvalid = errors.New("参数校验失败")
)

func init() {
	check.RegisterTagNameFunc(func(field reflect.StructField) string {
		if label := field.Tag.Get("label"); label != "" {
			return label
		}
		if name, _, _ := strings.Cut(field.Tag.Get("json"), ","); name != "" && name != "-" {
			return name
		}
		return field.Name
	})
	if err := zhtrans.RegisterDefaultTranslations(check, translator); err != nil {
		panic(err)
	}
}

// Struct 按 validate 标签校验结构体或结构体列表，返回首条错误。
func Struct(value any) (err error) {
	defer catchInvalidRule(&err)
	v := reflect.ValueOf(value)
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		v = v.Elem()
	}
	switch v.Kind() {
	case reflect.Struct:
		return firstError(check.Struct(v.Interface()))
	case reflect.Slice, reflect.Array:
		for i := 0; i < v.Len(); i++ {
			if err := Struct(v.Index(i).Interface()); err != nil {
				return err
			}
		}
		return nil
	default:
		return errInvalid
	}
}

// Var 使用 validator 规则校验单个参数。
func Var(value any, rules string) (err error) {
	defer catchInvalidRule(&err)
	return firstError(check.VarWithKey("参数", value, rules))
}

// 非法规则或不匹配的类型可能触发 validator panic。
func catchInvalidRule(err *error) {
	if recover() != nil {
		*err = errInvalid
	}
}

func firstError(err error) error {
	if err == nil {
		return nil
	}
	fields, ok := err.(validator.ValidationErrors)
	if !ok || len(fields) == 0 {
		return errInvalid
	}
	field := fields[0]
	message := field.Translate(translator)
	if message == "" || message == field.Error() {
		return errInvalid
	}
	// dive 会把用户提供的 map 键拼进字段名。
	if strings.HasSuffix(field.StructNamespace(), "]") {
		name, _, _ := strings.Cut(field.Field(), "[")
		// validator 用 uint8 记录字段长度，超长键可能截掉字段前缀。
		if len(field.Namespace()) > 255 || name == "" {
			return errInvalid
		}
		message = strings.ReplaceAll(message, field.Field(), name)
	}
	return errors.New(message)
}
