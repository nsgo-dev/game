// Package sizereport provides release package budget checks shared by release tooling and CI.
package sizereport

import "fmt"

// Package is one package of a release and its size.
type Package struct {
	// Name names the package, such as an archive or a bundle.
	Name string `json:"name"`
	// Bytes is the package's size in bytes.
	Bytes int64 `json:"bytes"`
}

// Report is the size of one release kind's packages against its budget.
type Report struct {
	// Kind names the release target the report measures, such as web.
	Kind string `json:"kind"`
	// Packages are the packages the total counts.
	Packages []Package `json:"packages"`
	// TotalBytes is the size of the release in bytes.
	TotalBytes int64 `json:"total_bytes"`
	// BudgetBytes is the most TotalBytes may be, or 0 or less for no budget.
	BudgetBytes int64 `json:"budget_bytes"`
}

// Passed reports whether the total fits the budget; a report without a budget always passes.
func (r Report) Passed() bool { return r.BudgetBytes <= 0 || r.TotalBytes <= r.BudgetBytes }

// Validate refuses negative byte counts and a package with no name or a negative size.
func (r Report) Validate() error {
	if r.TotalBytes < 0 || r.BudgetBytes < 0 {
		return fmt.Errorf("sizereport: byte counts must be non-negative")
	}
	for i, p := range r.Packages {
		if p.Name == "" || p.Bytes < 0 {
			return fmt.Errorf("sizereport: invalid package %d", i)
		}
	}
	return nil
}

// OverBudget returns Validate's error for an invalid report, an error naming how many bytes the total is over the budget, or nil when the report passes.
func (r Report) OverBudget() error {
	if err := r.Validate(); err != nil {
		return err
	}
	if r.Passed() {
		return nil
	}
	return fmt.Errorf("sizereport: %s package is %d bytes over budget", r.Kind, r.TotalBytes-r.BudgetBytes)
}
