package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"
)

type CustomFields map[string]CustomField

type CustomField struct {
	Value         any   `json:"value"`
	CustomFieldId int32 `json:"custom_field_id"`

	MultiValue []CustomField `json:"-"`
}

func (c CustomFields) SetString(key, value string) {
	if field, exists := c[key]; !exists {
		c[key] = CustomField{
			Value: value,
		}
	} else {
		field.Value = value
		c[key] = field
	}
}

func (c CustomFields) GetString(key string) (string, bool) {
	if value, exists := c[key]; exists {
		str, isStr := value.Value.(string)
		if isStr {
			return str, true
		}
	}
	return "", false
}

func (c CustomFields) SetStringSlices(key string, value []string) {
	values := make([]CustomField, 0, len(value))
	for _, mValue := range value {
		values = append(values, CustomField{
			Value: mValue,
		})
	}
	if field, exists := c[key]; !exists {
		c[key] = CustomField{
			MultiValue: values,
		}
	} else {
		field.MultiValue = values
		c[key] = field
	}
}

func (c CustomFields) GetStringSlices(key string) ([]string, bool) {
	if value, exists := c[key]; exists {
		values := []string{}
		if value.Value != nil {
			return []string{}, false
		}
		for _, mValue := range value.MultiValue {
			str, isStr := mValue.Value.(string)
			if isStr {
				values = append(values, str)
			} else {
				return []string{}, false
			}
		}
		return values, true
	}
	return []string{}, false
}

func (c CustomFields) SetInt(key string, value int) {
	if field, exists := c[key]; !exists {
		c[key] = CustomField{
			Value: value,
		}
	} else {
		field.Value = value
		c[key] = field
	}
}

func (c CustomFields) GetInt(key string) (int, bool) {
	if value, exists := c[key]; exists {
		switch v := value.Value.(type) {
		case int:
			return v, true
		case float64:
			return int(v), true
		}
	}
	return 0, false
}

func UnmarshalCustomFields(data []byte) (CustomFields, error) {
	customFields := CustomFields{}
	baseFields := map[string]any{}
	if err := json.Unmarshal(data, &baseFields); err != nil {
		return customFields, err
	}
	keys := maps.Keys(baseFields)
	for key := range keys {
		if !strings.HasPrefix(key, "custom_field_") {
			delete(baseFields, key)
		} else {
			data, err := json.Marshal(baseFields[key])
			if err != nil {
				return customFields, err
			}
			customField, err := unmarshalSingleCustomField(data)
			if err != nil {
				return customFields, err
			}
			customFields[key] = *customField
		}
	}
	return customFields, nil
}

func unmarshalSingleCustomField(data []byte) (*CustomField, error) {
	if len(data) == 0 {
		return nil, errors.New("custom_field is empty")
	}
	if data[0] == '[' {
		arrayCustomField := make([]CustomField, 0)
		if err := json.Unmarshal(data, &arrayCustomField); err != nil {
			return nil, err
		}
		return &CustomField{
			Value:         nil,
			MultiValue:    arrayCustomField,
			CustomFieldId: 0,
		}, nil
	}
	customField := CustomField{}
	if err := json.Unmarshal(data, &customField); err != nil {
		return nil, err
	}
	return &CustomField{
		Value:         customField.Value,
		CustomFieldId: customField.CustomFieldId,
	}, nil
}

func UnmarshalWithCustomFields[T any](data []byte, alias *T) (CustomFields, error) {
	if err := json.Unmarshal(data, alias); err != nil {
		return nil, err
	}
	return UnmarshalCustomFields(data)
}

// CustomFieldV2Prefix is the key prefix of custom fields in v2 APIs, followed by the custom field id.
// Unlike v1 ({"custom_field_x": {"value": ..., "custom_field_id": ...}}) v2 uses plain values: {"CustomField_20": "TEST"}.
const CustomFieldV2Prefix = "CustomField_"

func CustomFieldV2Key(id int32) string {
	return fmt.Sprintf("%s%d", CustomFieldV2Prefix, id)
}

// UnmarshalCustomFieldsV2 reads the v2 custom field format. null (unset) values are skipped.
func UnmarshalCustomFieldsV2(data []byte) (CustomFields, error) {
	customFields := CustomFields{}
	raw := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return customFields, err
	}
	for key, rawValue := range raw {
		idStr, found := strings.CutPrefix(key, CustomFieldV2Prefix)
		if !found {
			continue
		}
		id, err := strconv.ParseInt(idStr, 10, 32)
		if err != nil {
			return customFields, fmt.Errorf("invalid custom field key %q: %w", key, err)
		}
		var value any
		if err := json.Unmarshal(rawValue, &value); err != nil {
			return customFields, err
		}
		switch v := value.(type) {
		case nil:
			continue
		case []any:
			multiValue := make([]CustomField, 0, len(v))
			for _, item := range v {
				multiValue = append(multiValue, CustomField{Value: item})
			}
			customFields[key] = CustomField{CustomFieldId: int32(id), MultiValue: multiValue}
		default:
			customFields[key] = CustomField{CustomFieldId: int32(id), Value: v}
		}
	}
	return customFields, nil
}

func UnmarshalWithCustomFieldsV2[T any](data []byte, alias *T) (CustomFields, error) {
	if err := json.Unmarshal(data, alias); err != nil {
		return nil, err
	}
	return UnmarshalCustomFieldsV2(data)
}

// MarshalWithCustomFieldsV2 writes custom fields as plain values. Fields without a value are not sent.
func MarshalWithCustomFieldsV2[T any](p T, customFields CustomFields, skippedFields []string) ([]byte, error) {
	values := make(map[string]any, len(customFields))
	for key, field := range customFields {
		switch {
		case field.MultiValue != nil:
			multiValue := make([]any, 0, len(field.MultiValue))
			for _, item := range field.MultiValue {
				multiValue = append(multiValue, item.Value)
			}
			values[key] = multiValue
		case field.Value != nil:
			values[key] = field.Value
		}
	}
	return MarshalWithSpecialFields(p, CustomFields{}, values, skippedFields)
}

func MarshalWithSkippingFields[T any](
	p T,
	skippedFields []string,
) ([]byte, error) {
	return MarshalWithSpecialFields(p, CustomFields{}, make(map[string]any), skippedFields)
}

func MarshalWithSpecialFields[T any](
	p T,
	customFields CustomFields,
	extraFields map[string]any,
	skippedFields []string,
) ([]byte, error) {
	data, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}

	// Turn into map for merging
	out := make(map[string]any)
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	for _, k := range skippedFields {
		delete(out, k)
	}
	// Add extra fields back
	for k, v := range customFields {
		if v.Value != nil {
			out[k] = v
		}
		if v.MultiValue != nil {
			out[k] = v.MultiValue
		}
	}
	for k, v := range extraFields {
		out[k] = v
	}

	return json.Marshal(out)
}
