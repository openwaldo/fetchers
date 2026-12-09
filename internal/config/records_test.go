// Copyright (c) 2026 OpenWALDO Project contributors
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"strings"
	"testing"
)

func recordsConfiguration(input string) string {
	return `[corpus]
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
url = https://example.test/data.json
estimated-size = 1M

[input]
` + input
}

func TestParseAcceptsJSONRecordsPath(t *testing.T) {
	for name, input := range map[string]string{
		"record-map":               "format = json\ntype = record-map\nrecords = row\ntext = task\n",
		"nested path":              "format = json\ntype = record-map\nrecords = data.items\ntext = task\n",
		"dialogue-pair":            "format = json\ntype = dialogue-pair\nrecords = row\ntext = q\nresponse = a\n",
		"chat-messages":            "format = json\ntype = chat-messages\nrecords = row\nrole = turns[].role\ncontent = turns[].text\n",
		"ranked-conversation-tree": "format = json\ntype = ranked-conversation-tree\nrecords = row\ntext = text\nreplies = replies\nrank = rank\n",
	} {
		t.Run(name, func(t *testing.T) {
			file, err := Parse(strings.NewReader(recordsConfiguration(input)))
			if err != nil {
				t.Fatal(err)
			}
			section, _ := file.Input("example")
			if section.One("records") == "" {
				t.Fatalf("records was not retained: %+v", section.Values)
			}
		})
	}
}

func TestParseRejectsInvalidJSONRecordsPath(t *testing.T) {
	for name, test := range map[string]struct{ input, want string }{
		"jsonl format":    {"format = jsonl\ntype = record-map\nrecords = row\ntext = task\n", "records requires format json"},
		"parquet format":  {"format = parquet\ntype = record-map\nrecords = row\ntext = task\n", "records requires format json"},
		"xml-record":      {"format = xml\ntype = xml-record\nrecords = row\ntext = /doc\n", "records"},
		"untyped text":    {"format = text\nrecords = row\n", "records"},
		"empty segment":   {"format = json\ntype = record-map\nrecords = data..items\ntext = task\n", "dot-separated key path"},
		"array expansion": {"format = json\ntype = record-map\nrecords = row[]\ntext = task\n", "dot-separated key path"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Parse(strings.NewReader(recordsConfiguration(test.input)))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}
