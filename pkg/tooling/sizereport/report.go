// Package sizereport provides release package budget checks shared by release tooling and CI.
package sizereport

import "fmt"

type Package struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
}
type Report struct {
	Kind        string    `json:"kind"`
	Packages    []Package `json:"packages"`
	TotalBytes  int64     `json:"total_bytes"`
	BudgetBytes int64     `json:"budget_bytes"`
}

func (r Report) Passed() bool { return r.BudgetBytes <= 0 || r.TotalBytes <= r.BudgetBytes }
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
func (r Report) OverBudget() error {
	if err := r.Validate(); err != nil {
		return err
	}
	if r.Passed() {
		return nil
	}
	return fmt.Errorf("sizereport: %s package is %d bytes over budget", r.Kind, r.TotalBytes-r.BudgetBytes)
}
