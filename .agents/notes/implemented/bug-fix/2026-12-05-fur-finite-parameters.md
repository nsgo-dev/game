# Reject non-finite fur parameters

`GenerateFurMesh` now refuses NaN and infinite length, variation, width, and droop values before they can poison generated vertices. This keeps the public mesh generator deterministic and valid even when called directly, outside scene document validation.
