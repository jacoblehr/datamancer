package server

import (
	"context"
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"time"

	"datamancer/src/backend/domain"
)

// OpenLineage run events (https://openlineage.io) let a lineage service such
// as Marquez or a data catalog record what a headless run read and wrote.
const (
	lineageProducer   = "https://github.com/jacoblehr/datamancer"
	lineageEventURL   = "https://openlineage.io/spec/2-0-2/OpenLineage.json#/$defs/RunEvent"
	lineageSchemaURL  = "https://openlineage.io/spec/facets/1-1-1/SchemaDatasetFacet.json#/$defs/SchemaDatasetFacet"
	lineageStatsURL   = "https://openlineage.io/spec/facets/1-0-2/OutputStatisticsOutputDatasetFacet.json#/$defs/OutputStatisticsOutputDatasetFacet"
	lineageErrorURL   = "https://openlineage.io/spec/facets/1-0-1/ErrorMessageRunFacet.json#/$defs/ErrorMessageRunFacet"
	lineageJobTypeURL = "https://openlineage.io/spec/facets/2-0-3/JobTypeJobFacet.json#/$defs/JobTypeJobFacet"
	lineageNamespace  = "datamancer"
)

type lineageEvent struct {
	EventType string           `json:"eventType"`
	EventTime string           `json:"eventTime"`
	Producer  string           `json:"producer"`
	SchemaURL string           `json:"schemaURL"`
	Run       lineageRun       `json:"run"`
	Job       lineageJob       `json:"job"`
	Inputs    []lineageDataset `json:"inputs"`
	Outputs   []lineageDataset `json:"outputs"`
}

type lineageRun struct {
	RunID  string         `json:"runId"`
	Facets map[string]any `json:"facets,omitempty"`
}

type lineageJob struct {
	Namespace string         `json:"namespace"`
	Name      string         `json:"name"`
	Facets    map[string]any `json:"facets,omitempty"`
}

type lineageDataset struct {
	Namespace     string         `json:"namespace"`
	Name          string         `json:"name"`
	Facets        map[string]any `json:"facets,omitempty"`
	OutputFacets  map[string]any `json:"outputFacets,omitempty"`
	inputContract string
}

type lineageField struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// LineageEvent returns an OpenLineage RunEvent (COMPLETE, or FAIL with the
// error) for a finished headless run: the job is the recipe's workflow, the
// inputs are the files read (with their imported schema) and the output is
// the file or database table written (with its schema and row count).
// Nothing in it reveals cell values.
func (s *Server) LineageEvent(ctx context.Context, result *HeadlessResult, inputs map[string]string, target *domain.DatasetSource, runErr error) ([]byte, error) {
	run := result.Run
	event := lineageEvent{
		EventType: "COMPLETE", EventTime: time.Now().UTC().Format(time.RFC3339Nano),
		Producer: lineageProducer, SchemaURL: lineageEventURL,
		Run: lineageRun{RunID: run.ID},
		Job: lineageJob{Namespace: lineageNamespace, Name: run.WorkflowID, Facets: map[string]any{
			"jobType": map[string]any{"_producer": lineageProducer, "_schemaURL": lineageJobTypeURL,
				"processingType": "BATCH", "integration": "DATAMANCER", "jobType": "RECIPE"},
		}},
		Inputs: []lineageDataset{}, Outputs: []lineageDataset{},
	}
	if run.Provenance != nil && run.Provenance.WorkflowName != "" {
		event.Job.Name = run.Provenance.WorkflowName
	}
	if runErr != nil {
		event.EventType = "FAIL"
		event.Run.Facets = map[string]any{"errorMessage": map[string]any{
			"_producer": lineageProducer, "_schemaURL": lineageErrorURL,
			"message": runErr.Error(), "programmingLanguage": "GO"}}
	}
	for _, key := range slices.Sorted(maps.Keys(inputs)) {
		path, _ := filepath.Abs(inputs[key])
		dataset := lineageDataset{Namespace: "file", Name: path, inputContract: key}
		if run.Provenance != nil {
			contract := key
			if contract == "" {
				contract = "main"
			}
			if id := run.Provenance.Snapshots[contract]; id != "" {
				if meta, err := s.bindingDataset(ctx, id); err == nil {
					dataset.Facets = schemaFacet(meta.Columns)
				}
			}
		}
		event.Inputs = append(event.Inputs, dataset)
	}
	if runErr == nil {
		output := lineageDataset{Namespace: "file", Name: result.Output}
		if target != nil {
			file := target.FilePath
			if file == "" {
				file = target.DSN
			}
			abs, _ := filepath.Abs(file)
			output = lineageDataset{Namespace: "sqlite://" + abs, Name: target.Table}
		} else if abs, err := filepath.Abs(result.Output); err == nil {
			output.Name = abs
		}
		for _, artifact := range run.Artifacts {
			if id, _ := artifact.Meta["datasetId"].(string); id != "" {
				if meta, err := s.bindingDataset(ctx, id); err == nil {
					output.Facets = schemaFacet(meta.Columns)
				}
			}
		}
		output.OutputFacets = map[string]any{"outputStatistics": map[string]any{
			"_producer": lineageProducer, "_schemaURL": lineageStatsURL, "rowCount": run.Metrics.RowsOut}}
		event.Outputs = append(event.Outputs, output)
	}
	return json.MarshalIndent(event, "", "  ")
}

func schemaFacet(columns []domain.Column) map[string]any {
	fields := make([]lineageField, len(columns))
	for i, c := range columns {
		typ := c.DBType
		if typ == "" {
			typ = string(c.Type)
		}
		fields[i] = lineageField{Name: c.Name, Type: typ}
	}
	return map[string]any{"schema": map[string]any{"_producer": lineageProducer, "_schemaURL": lineageSchemaURL, "fields": fields}}
}
