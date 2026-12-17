# Broken spec fixture for TestProblemsAreFound

## 1. System rules

| ID | Rule | Req | Runs on |
|----|------|-----|---------|
| E-ALL-01 | Cites a missing requirement. | R-OK-01, R-GONE-01 | all |
| E-ALL-02 | Cites nothing. | none | all |
| E-LOC-01 | Local only. | R-OK-01 | local |

## Requirements not evaluated

| Requirement | Reason |
|-------------|--------|
| R-SKIP-01 | A reason. |
