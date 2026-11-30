# Game time

`gametime.Clock` advances a deterministic in-game day from explicit fixed durations, rolls season lengths, and skips to a sleep hour without reading the device clock. Time shorter than an in-game minute carries over in `Partial`, so stepping once per frame keeps the same time as one step of the total length, and a saved clock keeps it.
