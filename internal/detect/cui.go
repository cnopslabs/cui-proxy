package detect

import "regexp"

// Keep explicit markings distinct from contextual indicators. A technical
// subject on its own is too broad to be a useful signal.
var (
	cuiMarking = regexp.MustCompile(`(?im)^[\t ]*(?:#{1,6}[\t ]+)?(?:CUI|CONTROLLED UNCLASSIFIED INFORMATION|(?-i:CONTROLLED))[\t ]*\r?$|` +
		`\bCUI//[A-Z0-9]|\(CUI(?://[A-Z0-9/-]+)?\)|\bCUI[\t ]+categor(?:y|ies)[\t ]*:`)
	cuiDesignation = regexp.MustCompile(`(?i)\b(?:controlled\s+technical\s+information|covered\s+defense\s+information|export[-\s]+controlled\s+technical\s+(?:data|information))\b`)
	cuiContract    = regexp.MustCompile(`(?i)\b(?:(?:defense|DOD|department\s+of\s+defense)\s+(?:contracts?|procurement|programs?)|DFARS\s+252\.204-7012)\b`)
	cuiTechnical   = regexp.MustCompile(`(?i)\b(?:engineering\s+drawings?|manufacturing\s+(?:process\s+specifications?|tolerances?)|technical\s+data\s+packages?|source\s+code)\b`)
)

type cuiDetector struct{ name string }

func (d cuiDetector) Name() string       { return d.name }
func (cuiDetector) Class() string        { return "cui" }
func (cuiDetector) parallelCostly() bool { return true }

func (d cuiDetector) Find(s string) []Span {
	for _, re := range []*regexp.Regexp{cuiMarking, cuiDesignation} {
		if found := re.FindStringIndex(s); found != nil {
			return []Span{{Start: found[0], End: found[1], Rule: d.Name(), Class: d.Class()}}
		}
	}

	contract := cuiContract.FindStringIndex(s)
	if contract == nil {
		return nil
	}
	technical := cuiTechnical.FindStringIndex(s)
	if technical == nil {
		return nil
	}
	// Preserve both pieces of evidence in the span. The JSON adapter
	// refuses blocking spans that cross the boundaries of embedded fields.
	return []Span{{
		Start: min(contract[0], technical[0]), End: max(contract[1], technical[1]),
		Rule: d.Name(), Class: d.Class(),
	}}
}
