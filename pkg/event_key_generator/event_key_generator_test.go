package event_key_generator

import (
	"testing"

	"github.com/seznam/slo-exporter/pkg/stringmap"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
)

func TestEventKeyGenerator_generateEventKey(t *testing.T) {
	testCases := []struct {
		metadata stringmap.StringMap
		config   eventKeyGeneratorConfig
		result   string
	}{
		{metadata: stringmap.StringMap{"foo": "foo"}, config: eventKeyGeneratorConfig{FieldSeparator: ":", MetadataKeys: []string{}}, result: ""},
		{metadata: stringmap.StringMap{"foo": "foo"}, config: eventKeyGeneratorConfig{FieldSeparator: ":", MetadataKeys: []string{"bar"}}, result: ""},
		{metadata: stringmap.StringMap{"foo": "foo"}, config: eventKeyGeneratorConfig{FieldSeparator: ":", MetadataKeys: []string{"foo"}}, result: "foo"},
		{metadata: stringmap.StringMap{"foo": "foo", "bar": "bar"}, config: eventKeyGeneratorConfig{FieldSeparator: ":", MetadataKeys: []string{"foo"}}, result: "foo"},
		{metadata: stringmap.StringMap{"foo": "foo", "bar": "bar"}, config: eventKeyGeneratorConfig{FieldSeparator: ":", MetadataKeys: []string{"foo", "bar"}}, result: "foo:bar"},
		{metadata: stringmap.StringMap{"foo": "foo", "bar": ""}, config: eventKeyGeneratorConfig{FieldSeparator: ":", MetadataKeys: []string{"foo", "bar"}}, result: "foo:"},
		{metadata: stringmap.StringMap{"foo": "foo", "bar": "bar"}, config: eventKeyGeneratorConfig{FieldSeparator: "|", MetadataKeys: []string{"foo", "bar"}}, result: "foo|bar"},
		{metadata: stringmap.StringMap{"foo": "foo", "bar": "bar"}, config: eventKeyGeneratorConfig{FieldSeparator: ":", MetadataKeys: []string{"xxx", "bar"}}, result: "bar"},
	}
	for _, tc := range testCases {
		generator, err := NewFromConfig(tc.config, logrus.New())
		assert.NoError(t, err)
		assert.Equal(t, tc.result, generator.generateEventKey(tc.metadata))
	}
}

func TestEventKeySeparatorFromViper(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config map[string]string
		want   string
	}{
		{"default", nil, "a:b"},
		{"correct spelling", map[string]string{"fieldSeparator": "|"}, "a|b"},
		{"legacy spelling", map[string]string{"filedSeparator": "-"}, "a-b"},
		{"explicit empty separator", map[string]string{"fieldSeparator": ""}, "ab"},
		{"correct spelling wins", map[string]string{"filedSeparator": "-", "fieldSeparator": "|"}, "a|b"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := viper.New()
			v.Set("metadataKeys", []string{"first", "second"})
			for key, value := range tc.config {
				v.Set(key, value)
			}
			generator, err := NewFromViper(v, logrus.New())
			if err != nil {
				t.Fatal(err)
			}
			assert.Equal(t, tc.want, generator.generateEventKey(stringmap.StringMap{"first": "a", "second": "b"}))
		})
	}
}
