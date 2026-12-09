// Copyright (c) 2026 OpenWALDO Project contributors
// SPDX-License-Identifier: Apache-2.0

package fetcher

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/openwaldo/fetchers/internal/config"
)

func recordsInput(records string, text ...string) config.Section {
	return config.Section{Values: map[string][]string{
		"format": {"json"}, "type": {"record-map"}, "records": {records}, "text": text,
	}}
}

func TestInputManifestWritesRecordsPath(t *testing.T) {
	configuration, err := config.Parse(strings.NewReader(`[corpus]
id = example
title = Example
description = Example corpus.

[source]
name = Example
url = https://example.test/source
category = public-dataset
license = CC-BY-4.0
license-declaration = Creative Commons Attribution 4.0
language = en

[fetch]
fetcher = http
url = https://example.test/table.json
estimated-size = 1M

[input]
format = json
type = record-map
records = row
text = task
id = task_id
`))
	if err != nil {
		t.Fatal(err)
	}
	input := inputManifest(configuration, "example")
	if input["records"] != "row" {
		t.Fatalf("input manifest = %+v", input)
	}
}

func TestValidateJSONRecordsSamplesArrayElements(t *testing.T) {
	contents := `{"table_id":"tasks","column":[{"column_id":"task"}],"data":{"row":[{"task":"one"},{"task":"two"}]},"after":[1,{"x":2}]}`
	if err := validateJSON(strings.NewReader(contents), recordsInput("data.row", "task")); err != nil {
		t.Fatal(err)
	}
	// Envelope keys are not record fields once records is declared.
	err := validateJSON(strings.NewReader(contents), recordsInput("data.row", "table_id"))
	if err == nil || !strings.Contains(err.Error(), `mapped field path "table_id" was absent`) {
		t.Fatalf("error = %v", err)
	}
}

func TestValidateFetchedFileAppliesRecordsPath(t *testing.T) {
	path := writeValidationFixture(t, "table.json", `{"row":[{"task":"one"}]}`)
	if err := validateFetchedFile(path, recordsInput("row", "task"), false); err != nil {
		t.Fatal(err)
	}
}

func TestValidateJSONRecordsRejectsMalformedShapes(t *testing.T) {
	for name, test := range map[string]struct{ records, contents, want string }{
		"top-level array":     {"row", `[{"task":"one"}]`, "requires a top-level JSON object"},
		"missing key":         {"row", `{"rows":[{"task":"one"}]}`, `records path "row" is absent`},
		"intermediate scalar": {"data.row", `{"data":"row"}`, "traverses non-object key"},
		"null target":         {"row", `{"row":null}`, "does not name an array"},
		"object target":       {"row", `{"row":{"task":"one"}}`, "does not name an array"},
		"empty array":         {"row", `{"row":[]}`, "contains no records"},
		"non-object element":  {"row", `{"row":[{"task":"one"},2]}`, "JSON record 2 must contain an object"},
		"duplicate path key":  {"row", `{"row":[{"task":"one"}],"row":[]}`, `duplicate key "row"`},
		"malformed after":     {"row", `{"row":[{"task":"one"}],"after":[1,}`, "invalid character"},
		"second value":        {"row", `{"row":[{"task":"one"}]} {}`, "found another"},
	} {
		t.Run(name, func(t *testing.T) {
			err := validateJSON(strings.NewReader(test.contents), recordsInput(test.records, "task"))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}

// TestValidateJSONRecordsStreamsLargeEnvelope checks that validation of an
// envelope larger than WALDO's 64 MiB record bound does not decode it whole.
func TestValidateJSONRecordsStreamsLargeEnvelope(t *testing.T) {
	if testing.Short() {
		t.Skip("writes an 80 MiB fixture")
	}
	path := filepath.Join(t.TempDir(), "large.json")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := bufio.NewWriterSize(file, 1<<20)
	filler := strings.Repeat("x", 4000)
	writer.WriteString(`{"table_id":"large","row":[`)
	for index := 0; index < 20_000; index++ {
		if index > 0 {
			writer.WriteByte(',')
		}
		fmt.Fprintf(writer, `{"task":"task %d %s"}`, index, filler)
	}
	writer.WriteString(`]}`)
	if err := writer.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	reader, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	info, _ := reader.Stat()
	if info.Size() <= 64<<20 {
		t.Fatalf("fixture is %d bytes; want more than 64 MiB", info.Size())
	}
	runtime.GC()
	sampler := &peakHeapReader{reader: reader}
	if err := validateJSON(sampler, recordsInput("row", "task")); err != nil {
		t.Fatal(err)
	}
	if sampler.peak > 64<<20 {
		t.Fatalf("peak heap in use = %d MiB; want at most 64 MiB", sampler.peak>>20)
	}
}

type peakHeapReader struct {
	reader io.Reader
	reads  int
	peak   uint64
}

func (reader *peakHeapReader) Read(buffer []byte) (int, error) {
	reader.reads++
	if reader.reads%64 == 0 {
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		reader.peak = max(reader.peak, stats.HeapInuse)
	}
	return reader.reader.Read(buffer)
}
