package noleak

import (
	"context"
	"fmt"
	"time"
)

func reviewable(f Finding) bool { return f.Status == "pending" || f.Status == "held" }

// The persisted findings form a queue, consumed by one worker independently of
// browser requests. Closing the page never cancels inference.
func (s *Store) enqueueAnalysis(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.copySession()
	for i, f := range v.Findings {
		if f.ID != id {
			continue
		}
		if !reviewable(f) {
			return fmt.Errorf("処理済みの項目です")
		}
		if f.AnalysisStatus == "running" {
			return nil
		}
		f.Analysis = nil
		f.AnalysisStatus = "queued"
		f.AnalysisError = ""
		v.Findings[i] = f
		if err := s.save(v); err != nil {
			return err
		}
		s.session = v
		return nil
	}
	return fmt.Errorf("項目がありません")
}

func (s *Store) nextAnalysis() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, f := range s.session.Findings {
		if !reviewable(f) || f.Analysis != nil || f.AnalysisStatus == "error" || f.AnalysisStatus == "running" {
			continue
		}
		v := s.copySession()
		v.Findings[i].AnalysisStatus = "running"
		v.Findings[i].AnalysisError = ""
		if err := s.save(v); err != nil {
			return "", err
		}
		s.session = v
		return f.ID, nil
	}
	return "", nil
}

func (s *Store) finishAnalysisError(id string, jobErr error, canceled bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.copySession()
	for i, f := range v.Findings {
		if f.ID != id || !reviewable(f) || f.Analysis != nil {
			continue
		}
		if canceled {
			f.AnalysisStatus = "queued"
			f.AnalysisError = ""
		} else {
			f.AnalysisStatus = "error"
			f.AnalysisError = jobErr.Error()
		}
		v.Findings[i] = f
		if s.save(v) == nil {
			s.session = v
		}
		return
	}
}

func (s *Store) runAnalysisQueue(ctx context.Context) {
	// Resume a job interrupted by a previous process.
	s.mu.Lock()
	for i := range s.session.Findings {
		if s.session.Findings[i].AnalysisStatus == "running" {
			s.session.Findings[i].AnalysisStatus = "queued"
		}
	}
	s.mu.Unlock()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		id, err := s.nextAnalysis()
		if err == nil && id != "" {
			if err = s.analyze(ctx, id); err != nil {
				s.finishAnalysisError(id, err, ctx.Err() != nil)
			}
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
