package command

import (
	"time"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"

	"github.com/evilmartians/lefthook/v2/internal/logger"
	"github.com/evilmartians/lefthook/v2/internal/run/result"
)

const (
	skippedResult = iota
	passedResult
	warnedResult
	failedResult
	resultStatusCount
)

// Each sibling list is bucketed in display order.
type resultRows [resultStatusCount][]resultRow

type resultRow struct {
	children *resultRows
	name     string
	text     string
	duration time.Duration
}

type resultReport struct {
	rows      resultRows
	jobCounts [resultStatusCount]int
	failed    bool
}

func (report *resultReport) collect(
	results []result.Result,
	rows *resultRows,
	visible [resultStatusCount]bool,
) {
	for _, res := range results {
		var status int
		switch {
		case res.Skipped():
			status = skippedResult
		case res.Successful():
			status = passedResult
		case res.Warned():
			status = warnedResult
		case res.Failed():
			status = failedResult
			report.failed = true
		default:
			continue
		}

		if res.Sub == nil {
			report.jobCounts[status]++
		}

		showRow := rows != nil && visible[status]
		var children *resultRows
		if len(res.Sub) > 0 {
			if rows != nil && (showRow || visible[passedResult]) {
				children = new(resultRows)
			}

			passedBefore := report.jobCounts[passedResult]
			report.collect(res.Sub, children, visible)
			// Keep the group as context when a filter displays its passing jobs.
			showRow = showRow || children != nil && visible[passedResult] && report.jobCounts[passedResult] > passedBefore
		}

		if showRow {
			rows[status] = append(rows[status], resultRow{
				children: children,
				name:     res.Name,
				text:     res.Text(),
				duration: res.Duration,
			})
		}
	}
}

func (rows *resultRows) buildTable(exLogger *logger.ExecutionLogger) *table.Table {
	if len(rows[skippedResult])+len(rows[passedResult])+len(rows[warnedResult])+len(rows[failedResult]) == 0 {
		return nil
	}

	t := table.New().
		Border(lipgloss.HiddenBorder()).
		BorderTop(false).
		BorderBottom(false).
		BorderLeft(false).
		BorderRight(false)
	rows.appendTo(t, exLogger, 0)

	return t
}

func (rows *resultRows) appendTo(t *table.Table, exLogger *logger.ExecutionLogger, indent int) {
	styles := [resultStatusCount]struct {
		sign      string
		color     logger.Color
		textColor logger.Color
	}{
		skippedResult: {sign: logger.SkipSign, color: logger.ColorGray, textColor: logger.ColorYellow},
		passedResult:  {sign: logger.SuccessSign, color: logger.ColorGreen},
		warnedResult:  {sign: logger.WarningSign, color: logger.ColorYellow, textColor: logger.ColorYellow},
		failedResult:  {sign: logger.FailureSign, color: logger.ColorRed, textColor: logger.ColorRed},
	}
	for status, siblings := range rows {
		if len(siblings) == 0 {
			continue
		}
		style := styles[status]
		sign := exLogger.Paint(style.color, style.sign)
		for _, row := range siblings {
			var text string
			if row.text != "" {
				text = exLogger.Paint(style.textColor, row.text)
			}
			exLogger.AddResult(
				t,
				indent,
				sign,
				exLogger.Paint(style.color, row.name),
				row.duration,
				text,
			)
			if row.children != nil {
				row.children.appendTo(t, exLogger, indent+1)
			}
		}
	}
}
