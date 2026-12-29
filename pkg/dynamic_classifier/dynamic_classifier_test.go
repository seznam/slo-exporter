package dynamic_classifier

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"

	"github.com/seznam/slo-exporter/pkg/event"
	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newClassifier(t *testing.T, config classifierConfig) *DynamicClassifier {
	classifier, err := New(config, logrus.New())
	if err != nil {
		t.Error(err)
	}
	return classifier
}

func goldenFile(t *testing.T) []string {
	return []string{filepath.Join("testdata", t.Name()+".golden")}
}

func TestLoadExactMatchesFromMultipleCSV(t *testing.T) {
	config := classifierConfig{
		ExactMatchesCsvFiles: goldenFile(t),
	}
	classifier := newClassifier(t, config)

	expectedClassification := newTestSloClassification()
	expectedExactMatches := newMemoryExactMatcher(logrus.New())
	expectedExactMatches.exactMatches["GET:/testing-endpoint"] = expectedClassification

	classification, err := classifier.exactMatches.get("GET:/testing-endpoint")
	assert.NoError(t, err)
	assert.Equal(t, classification, expectedClassification)
}

func TestLoadRegexpMatchesFromMultipleCSV(t *testing.T) {
	config := classifierConfig{
		RegexpMatchesCsvFiles: goldenFile(t),
	}
	classifier := newClassifier(t, config)

	expectedClassification := newTestSloClassification()
	expectedRegexpSloClassification := &regexpSloClassification{
		regexpCompiled: regexp.MustCompile(".*"),
		classification: expectedClassification,
	}
	expectedExactMatches := newRegexpMatcher(logrus.New())
	expectedExactMatches.matchers = append(expectedExactMatches.matchers, expectedRegexpSloClassification)

	classification, err := classifier.regexpMatches.get("foo")
	assert.NoError(t, err)
	assert.Equal(t, expectedClassification, classification)
}

func TestClassificationByExactMatches(t *testing.T) {
	config := classifierConfig{
		ExactMatchesCsvFiles: goldenFile(t),
	}
	classifier := newClassifier(t, config)

	data := []struct {
		endpoint               string
		expectedClassification *event.SloClassification
		expectedOk             bool
	}{
		{"GET:/testing-endpoint", newTestSloClassification(), true},
		{"non-classified-endpoint", nil, false},
	}

	for _, ec := range data {
		newEvent := &event.Raw{
			SloClassification: ec.expectedClassification,
		}
		newEvent.SetEventKey(ec.endpoint)

		ok, err := classifier.Classify(newEvent)
		if err != nil {
			t.Fatalf("Failed to classify %+v - %+v", newEvent, err)
		}

		assert.Equal(t, ec.expectedOk, ok)
		if !reflect.DeepEqual(ec.expectedClassification, newEvent.SloClassification) {
			t.Errorf("Classification does not match %+v != %+v", ec.expectedClassification, newEvent.SloClassification)
		}
	}
}

func TestClassificationByRegexpMatches(t *testing.T) {
	config := classifierConfig{
		RegexpMatchesCsvFiles: goldenFile(t),
	}
	classifier := newClassifier(t, config)

	data := []struct {
		endpoint               string
		expectedClassification *event.SloClassification
		expectedOk             bool
	}{
		{"/api/test/asdf", newTestSloClassification(), true},
		{"/api/asdf", newTestSloClassification(), true},
		{"non-classified-endpoint", nil, false},
	}

	for _, ec := range data {
		newEvent := &event.Raw{
			SloClassification: ec.expectedClassification,
		}
		newEvent.SetEventKey(ec.endpoint)

		ok, err := classifier.Classify(newEvent)
		if err != nil {
			t.Fatalf("Failed to classify %+v - %+v", newEvent, err)
		}

		assert.Equal(t, ec.expectedOk, ok)
		if !reflect.DeepEqual(ec.expectedClassification, newEvent.SloClassification) {
			t.Errorf("Classification does not match %+v != %+v", ec.expectedClassification, newEvent.SloClassification)
		}
	}
}

func Test_DynamicClassifier_Classify_UpdatesEmptyCache(t *testing.T) {
	eventKey := "GET:/testing-endpoint"
	classifiedEvent := &event.Raw{
		SloClassification: &event.SloClassification{
			Domain: "domain",
			App:    "app",
			Class:  "class",
		},
	}
	classifiedEvent.SetEventKey(eventKey)

	// test that classified event updates an empty exact matches cache
	classifier := newClassifier(t, classifierConfig{})
	ok, err := classifier.Classify(classifiedEvent)
	if !ok || err != nil {
		t.Fatalf("unable to classify tested event %+v: %v", classifiedEvent, err)
	}
	classification, err := classifier.exactMatches.get(eventKey)
	if err != nil {
		t.Fatalf("error while getting the tested event key from exact Matches classifier: %v", err)
	}
	if !reflect.DeepEqual(classifiedEvent.SloClassification, classification) {
		t.Errorf("event classification '%+v' did not propagate to classifier exact matches cache: %+v", classifiedEvent.SloClassification, classification)
	}
}

// test that classified event updates dynamic classifier cache as initialized from golden file.
func Test_DynamicClassifier_Classify_OverridesCacheFromConfig(t *testing.T) {
	eventKey := "GET:/testing-endpoint"
	classifiedEvent := &event.Raw{
		SloClassification: &event.SloClassification{
			Domain: "domain",
			App:    "app",
			Class:  "class",
		},
	}
	classifiedEvent.SetEventKey(eventKey)

	classifier := newClassifier(t, classifierConfig{RegexpMatchesCsvFiles: goldenFile(t)})

	ok, err := classifier.Classify(classifiedEvent)
	if !ok || err != nil {
		t.Fatalf("unable to classify tested event %+v: %v", classifiedEvent, err)
	}
	classification, err := classifier.exactMatches.get(eventKey)
	if err != nil {
		t.Fatalf("error while getting the tested event key from exact Matches classifier: %v", err)
	}
	if !reflect.DeepEqual(classifiedEvent.SloClassification, classification) {
		t.Errorf("classifier cache '%+v' for event_key '%s' was not updated with classification from the classified event '%+v'.", classifiedEvent.SloClassification, eventKey, classification)
	}
}

// test that classified event updates dynamic classifier cache build from previous classified events.
func Test_DynamicClassifier_Classify_OverridesCacheFromPreviousClassifiedEvent(t *testing.T) {
	eventKey := "GET:/testing-endpoint"
	eventClasses := []string{"class1", "class2"}

	classifier := newClassifier(t, classifierConfig{})
	for _, eventClass := range eventClasses {
		classifiedEvent := &event.Raw{
			SloClassification: &event.SloClassification{
				Domain: "domain",
				App:    "app",
				Class:  eventClass,
			},
		}
		classifiedEvent.SetEventKey(eventKey)

		ok, err := classifier.Classify(classifiedEvent)
		if !ok || err != nil {
			t.Fatalf("unable to classify tested event %+v: %v", classifiedEvent, err)
		}
		classification, err := classifier.exactMatches.get(eventKey)
		if err != nil {
			t.Fatalf("error while getting the tested event key from exact Matches classifier: %v", err)
		}
		if !reflect.DeepEqual(classifiedEvent.SloClassification, classification) {
			t.Errorf("classifier cache '%+v' for event_key '%s' was not updated with classification from the classified event '%+v'.", classifiedEvent.SloClassification, eventKey, classification)
		}
	}
}

func Test_DynamicClassifier_Classify_metadataKeyToLabel(t *testing.T) {
	testCases := map[string]string{
		"foo":    "metadata_foo",
		"fooBar": "metadata_foo_bar",
		"FooBar": "metadata_foo_bar",
		"foobar": "metadata_foobar",
		"":       "metadata_",
	}
	for input, output := range testCases {
		assert.Equal(t, output, metadataKeyToLabel(input))
	}
}

func TestDuplicateCSVKeysWarnWithoutChangingPrecedence(t *testing.T) {
	dir := t.TempDir()
	first, second := filepath.Join(dir, "first.csv"), filepath.Join(dir, "second.csv")
	require.NoError(t, os.WriteFile(first, []byte("domain,app,first,/users\n"), 0600))
	require.NoError(t, os.WriteFile(second, []byte("domain,app,other,/posts\ndomain,app,second,/users\n"), 0600))
	for _, tc := range []struct {
		name, want string
	}{
		{"exact", "second"},
		{"regexp", "first"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logger, hook := test.NewNullLogger()
			logger.SetLevel(logrus.WarnLevel)
			classifier, err := New(classifierConfig{}, logger)
			require.NoError(t, err)
			m := classifier.exactMatches
			if tc.name == "regexp" {
				m = classifier.regexpMatches
			}
			require.NoError(t, classifier.loadMatchesFromMultipleCSV(m, []string{first, second}))
			require.Len(t, hook.AllEntries(), 1)
			require.Equal(t, logrus.WarnLevel, hook.LastEntry().Level)
			require.Equal(t, "/users", hook.LastEntry().Data["key"])
			require.Equal(t, second, hook.LastEntry().Data["file"])
			require.Equal(t, first, hook.LastEntry().Data["previous_file"])
			got, err := m.get("/users")
			require.NoError(t, err)
			require.Equal(t, tc.want, got.Class)
		})
	}
}
