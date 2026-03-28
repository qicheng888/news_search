package crawltrace

import (
	"log"
	"time"

	"news_search/internal/application/crawl"
)

type eventLogger interface {
	Printf(format string, v ...any)
}

type LoggerTrace struct {
	logger eventLogger
}

func New(logger eventLogger) *LoggerTrace {
	if logger == nil {
		logger = log.Default()
	}
	return &LoggerTrace{logger: logger}
}

func (t *LoggerTrace) RunStart(seedCount int, concurrency, maxPages int) {
	t.logger.Printf("crawlerd run start seeds=%d concurrency=%d max_pages=%d", seedCount, concurrency, maxPages)
}

func (t *LoggerTrace) WorkerStart(workerID int, url string) {
	t.logger.Printf("crawlerd worker=%02d status=start url=%s", workerID, url)
}

func (t *LoggerTrace) WorkerSkip(workerID int, url, reason string, duration time.Duration) {
	t.logger.Printf(
		"crawlerd worker=%02d status=skip reason=%s duration_ms=%d url=%s",
		workerID,
		reason,
		duration.Milliseconds(),
		url,
	)
}

func (t *LoggerTrace) WorkerSuccess(workerID int, url string, discoveredLinks int, duration time.Duration) {
	t.logger.Printf(
		"crawlerd worker=%02d status=success links=%d duration_ms=%d url=%s",
		workerID,
		discoveredLinks,
		duration.Milliseconds(),
		url,
	)
}

func (t *LoggerTrace) WorkerFailure(workerID int, url, stage string, err error, duration time.Duration) {
	t.logger.Printf(
		"crawlerd worker=%02d status=failed stage=%s duration_ms=%d url=%s err=%v",
		workerID,
		stage,
		duration.Milliseconds(),
		url,
		err,
	)
}

func (t *LoggerTrace) RunComplete(result crawl.Result) {
	t.logger.Printf(
		"crawlerd run complete attempted=%d indexed=%d skipped=%d failed=%d",
		result.Attempted,
		result.Indexed,
		result.Skipped,
		result.Failed,
	)
}
