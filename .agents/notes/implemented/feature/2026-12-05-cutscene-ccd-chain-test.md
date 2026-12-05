# CCD chain runtime coverage

The arbitrary IK chain runtime now has a regression test that drives a four-joint chain through the CCD solver, verifies the tip reaches an in-reach target, and checks every segment retains its authored length. This protects the scene-object conversion path separately from FABRIK coverage.
