package feature_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"app/services/evaluation"
	"app/tests"

	"go.laravel.com/db"
)

func TestEvaluationPersistenceReviewsAndEncryption(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	ds := evaluation.BuiltinDatasets("default")[0]
	rev, err := evaluation.SaveDataset(ctx, ds, "")
	if err != nil || rev == "" {
		t.Fatalf("save dataset: %v", err)
	}
	loaded, err := evaluation.GetDataset(ctx, "default", ds.ID)
	if err != nil || loaded.Revision != rev || len(loaded.Cases) != len(ds.Cases) {
		t.Fatalf("get dataset: %v %#v", err, loaded)
	}
	loaded.Name = "Updated"
	if _, err := evaluation.SaveDataset(ctx, loaded, "stale"); err == nil {
		t.Fatal("stale dataset revision accepted")
	}
	if rev2, err := evaluation.SaveDataset(ctx, loaded, rev); err != nil || rev2 == rev {
		t.Fatalf("update dataset: %v", err)
	}
	listed, err := evaluation.ListDatasets(ctx, "default")
	if err != nil || len(listed) != 1 {
		t.Fatalf("list datasets: %v %#v", err, listed)
	}
	cipher, err := db.SelectOne[string](ctx, "select ciphertext from chichi_evaluation_datasets where id=?", ds.ID)
	if err != nil || strings.Contains(cipher, ds.Cases[0].Input) {
		t.Fatalf("dataset stored plaintext: %v", err)
	}
	report, err := evaluation.Run(ctx, loaded, evaluation.SubjectFunc{SubjectID: "agent-1", Run: func(context.Context, evaluation.Case) (evaluation.Actual, error) {
		return evaluation.Actual{Output: "Hello", LatencyMS: 10}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	report.SubjectType = "agent"
	if err := evaluation.SaveRun(ctx, "default", report); err != nil {
		t.Fatal(err)
	}
	runs, err := evaluation.ListRuns(ctx, "default", ds.ID)
	if err != nil || len(runs) != 1 || runs[0].RunID != report.RunID {
		t.Fatalf("list runs: %v %#v", err, runs)
	}
	msgID := int64(42)
	review := evaluation.QualityReview{Workspace: "default", Scope: strings.Repeat("a", 64), MessageID: &msgID, Operator: "operator", Rating: -1, Categories: []string{"incorrect_tool"}, IncorrectTool: true, SuggestedCorrection: "Use lookup tool first", CreatedAt: time.Now().UTC()}
	if err := evaluation.RecordReview(ctx, review); err != nil {
		t.Fatal(err)
	}
	if err := evaluation.RecordReview(ctx, evaluation.QualityReview{Workspace: "default", Operator: "op", Rating: 0}); err == nil {
		t.Fatal("invalid review rating accepted")
	}
	reviews, err := evaluation.ListReviews(ctx, "default", 10)
	if err != nil || len(reviews) != 1 || reviews[0].Rating != -1 || !reviews[0].IncorrectTool || *reviews[0].MessageID != 42 {
		t.Fatalf("reviews: %v %#v", err, reviews)
	}
}
