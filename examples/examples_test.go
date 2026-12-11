// SPDX-FileCopyrightText: The OpenArtifact Authors
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package examples_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/serializer/json"

	"github.com/openartifact/provider-openartifact/apis"
)

// Every example of this provider's own kinds must decode strictly into its Go
// type, so a renamed or removed field cannot leave a stale example behind.
func TestExamplesMatchTheAPI(t *testing.T) {
	t.Parallel()

	scheme := runtime.NewScheme()
	if err := apis.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	dec := json.NewSerializerWithOptions(json.DefaultMetaFactory, scheme, scheme, json.SerializerOptions{Yaml: true, Strict: true})

	files, err := filepath.Glob("*.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no examples found: %v", err)
	}

	checked := 0

	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}

		for _, doc := range strings.Split(string(raw), "\n---\n") {
			if !strings.Contains(doc, "crossplane.io/v1alpha1") || strings.Contains(doc, "pkg.crossplane.io") {
				continue
			}

			if _, _, err := dec.Decode([]byte(doc), nil, nil); err != nil {
				t.Errorf("%s: %v", f, err)

				continue
			}

			checked++
		}
	}

	if checked < 12 {
		t.Errorf("decoded %d documents, want every managed resource and config example", checked)
	}
}
