package rag

import (
	"math"
	"strings"
	"time"
)

type RetrievalCase struct {
	ID        string        `json:"id,omitempty"`
	Query     string        `json:"query"`
	Relevant  []string      `json:"relevant"`
	Retrieved []string      `json:"retrieved"`
	Latency   time.Duration `json:"latency,omitempty"`
	Citations []string      `json:"citations,omitempty"`
	Answer    string        `json:"answer,omitempty"`
	Evidence  string        `json:"evidence,omitempty"`
}

type RetrievalReport struct {
	Cases            int     `json:"cases"`
	K                int     `json:"k"`
	RecallAtK        float64 `json:"recall_at_k"`
	PrecisionAtK     float64 `json:"precision_at_k"`
	MRR              float64 `json:"mrr"`
	NDCG             float64 `json:"ndcg"`
	CitationAccuracy float64 `json:"citation_correctness"`
	Groundedness     float64 `json:"groundedness"`
	AverageLatencyMS float64 `json:"average_latency_ms"`
}

func RecallAtK(relevant, retrieved []string, k int) float64 {
	if len(relevant) == 0 || k <= 0 {
		return 0
	}
	rel := map[string]bool{}
	for _, id := range relevant {
		rel[id] = true
	}
	hits := 0
	seen := map[string]bool{}
	for i, id := range retrieved {
		if i >= k {
			break
		}
		if rel[id] && !seen[id] {
			seen[id] = true
			hits++
		}
	}
	return float64(hits) / float64(len(rel))
}

func PrecisionAtK(relevant, retrieved []string, k int) float64 {
	if len(retrieved) == 0 || k <= 0 {
		return 0
	}
	rel := map[string]bool{}
	for _, id := range relevant {
		rel[id] = true
	}
	hits := 0
	count := 0
	seen := map[string]bool{}
	for i, id := range retrieved {
		if i >= k {
			break
		}
		count++
		if rel[id] && !seen[id] {
			seen[id] = true
			hits++
		}
	}
	if count == 0 {
		return 0
	}
	return float64(hits) / float64(count)
}

func ReciprocalRank(relevant, retrieved []string) float64 {
	rel := map[string]bool{}
	for _, id := range relevant {
		rel[id] = true
	}
	seen := map[string]bool{}
	for i, id := range retrieved {
		if rel[id] && !seen[id] {
			return 1.0 / float64(i+1)
		}
	}
	return 0
}

func NDCGAtK(relevant, retrieved []string, k int) float64 {
	if len(relevant) == 0 || k <= 0 {
		return 0
	}
	rel := map[string]bool{}
	for _, id := range relevant {
		rel[id] = true
	}
	dcg := 0.0
	seen := map[string]bool{}
	for i, id := range retrieved {
		if i >= k {
			break
		}
		if rel[id] && !seen[id] {
			seen[id] = true
			dcg += 1.0 / math.Log2(float64(i+2))
		}
	}
	idealCount := len(rel)
	if idealCount > k {
		idealCount = k
	}
	idcg := 0.0
	for i := 0; i < idealCount; i++ {
		idcg += 1.0 / math.Log2(float64(i+2))
	}
	if idcg == 0 {
		return 0
	}
	return dcg / idcg
}

// CitationCorrectness is the fraction of returned citations that exist in the
// supplied valid source IDs. It checks attribution validity, not entailment.
func CitationCorrectness(citations, validSources []string) float64 {
	if len(citations) == 0 {
		return 0
	}
	valid := map[string]bool{}
	for _, id := range validSources {
		valid[id] = true
	}
	correct := 0
	for _, id := range citations {
		if valid[id] {
			correct++
		}
	}
	return float64(correct) / float64(len(citations))
}

var groundedStopwords = map[string]bool{"the": true, "a": true, "an": true, "and": true, "or": true, "to": true, "of": true, "in": true, "is": true, "are": true, "yang": true, "dan": true, "di": true, "ke": true, "dari": true}

// Groundedness is an approximate lexical coverage metric: the fraction of
// content words in an answer that also appear in supplied evidence. It helps
// regression testing but does not prove factual entailment.
func Groundedness(answer, evidence string) float64 {
	terms := tokenize(answer)
	evidenceTerms := map[string]bool{}
	for _, term := range tokenize(evidence) {
		evidenceTerms[term] = true
	}
	total := 0
	supported := 0
	seen := map[string]bool{}
	for _, term := range terms {
		if groundedStopwords[term] || seen[term] {
			continue
		}
		seen[term] = true
		total++
		if evidenceTerms[term] {
			supported++
		}
	}
	if total == 0 {
		return 0
	}
	return float64(supported) / float64(total)
}

func EvaluateRetrieval(cases []RetrievalCase, k int) RetrievalReport {
	report := RetrievalReport{Cases: len(cases), K: k}
	if len(cases) == 0 || k <= 0 {
		return report
	}
	totalLatency := time.Duration(0)
	groundedCases := 0
	citationCases := 0
	for _, c := range cases {
		report.RecallAtK += RecallAtK(c.Relevant, c.Retrieved, k)
		report.PrecisionAtK += PrecisionAtK(c.Relevant, c.Retrieved, k)
		report.MRR += ReciprocalRank(c.Relevant, c.Retrieved)
		report.NDCG += NDCGAtK(c.Relevant, c.Retrieved, k)
		totalLatency += c.Latency
		if len(c.Citations) > 0 {
			report.CitationAccuracy += CitationCorrectness(c.Citations, c.Relevant)
			citationCases++
		}
		if strings.TrimSpace(c.Answer) != "" {
			report.Groundedness += Groundedness(c.Answer, c.Evidence)
			groundedCases++
		}
	}
	n := float64(len(cases))
	report.RecallAtK /= n
	report.PrecisionAtK /= n
	report.MRR /= n
	report.NDCG /= n
	report.AverageLatencyMS = float64(totalLatency.Microseconds()) / 1000.0 / n
	if citationCases > 0 {
		report.CitationAccuracy /= float64(citationCases)
	}
	if groundedCases > 0 {
		report.Groundedness /= float64(groundedCases)
	}
	return report
}
