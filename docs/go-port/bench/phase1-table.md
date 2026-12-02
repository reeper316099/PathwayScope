| Operation | JavaScript (Node v22.15.1) | Go run 1 | Go run 2 | Go run 3 | Speed-up (Go run 3 vs JS) | Go memory per op (run 3) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| parseGeneList 5000 (5,000 identifiers, newline separated) | 2.11 ms | 4.72 ms | 4.85 ms | 4.13 ms | 0.5x | 2.6 MB, 15023 allocs |
| parseGeneList messy 20000 (20,000 quoted tokens) | 8.16 ms | 18.2 ms | 18.5 ms | 15.8 ms | 0.5x | 7.2 MB, 26959 allocs |
| buildHierarchy (2757 nested nodes) | 0.425 ms | 0.624 ms | 0.655 ms | 0.625 ms | 0.7x | 1.5 MB, 10840 allocs |
| searchByName (two words over all pathways) | 0.160 ms | 0.329 ms | 0.329 ms | 0.327 ms | 0.5x | 0.1 MB, 1443 allocs |
| flattenVisible (all open) (every node expanded) | 0.645 ms | 0.559 ms | 0.564 ms | 0.556 ms | 1.2x | 0.8 MB, 4080 allocs |
| buildNetwork top 50 (500 rows, 50 shown) | 0.774 ms | 1.73 ms | 1.71 ms | 1.71 ms | 0.5x | 1.0 MB, 11858 allocs |
| enrichmentToCsv 5000 (5,000 rows) | 4.23 ms | 13.4 ms | 13.5 ms | 4.39 ms | 1.0x | 4.2 MB, 98719 allocs |
| formatPValue x100000 (100,000 values) | 9.02 ms | 138 ms | 136 ms | 20.0 ms | 0.5x | 6.7 MB, 599174 allocs |
| computeUsage (2,000 items, 30,000 cache entries) | 2769 ms | 374 ms | 4.44 ms | 4.45 ms | 621.8x | 5.9 MB, 27435 allocs |
| storageBreakdown (same data) | 2949 ms | 380 ms | 0.945 ms | 0.945 ms | 3120.1x | 0.0 MB, 213 allocs |
| parseSession 20000 rows (6.0 MB file) | 10.4 ms | 64.9 ms | 63.2 ms | 62.9 ms | 0.2x | 41.2 MB, 800985 allocs |
| serializeSession 20000 (20,000 rows) | 11.0 ms | 16.2 ms | 15.6 ms | 15.7 ms | 0.7x | 25.9 MB, 18 allocs |
