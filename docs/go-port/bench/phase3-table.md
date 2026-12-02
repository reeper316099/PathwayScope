| Operation | JavaScript | Go run 1 | Go run 2 | Go run 3 | Go run 4 | Go (last) vs JS | Go memory per op (last) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| searchGene x1000 (8 KB reply) | 15.3 ms | 58.4 ms | 53.8 ms | 55.8 ms | 41.7 ms | 0.37x | 17.1 MB, 299151 allocs |
| getPathwayDetails x1000 (6.5 KB reply) | 23.9 ms | 75.4 ms | 71.7 ms | 85.8 ms | 80.2 ms | 0.30x | 31.3 MB, 398272 allocs |
| getParticipants x500 (28 KB reply) | 28.5 ms | 198.4 ms | 190.3 ms | 244.4 ms | 188.4 ms | 0.15x | 43.4 MB, 541185 allocs |
| getLowestPathways x500 (25 KB reply) | 30.2 ms | 121.5 ms | 114.0 ms | 78.7 ms | 65.9 ms | 0.46x | 41.6 MB, 476232 allocs |
| getHierarchy x20 (about 2,700 nested pathways) | 31.3 ms | 51.9 ms | 52.1 ms | 47.2 ms | 47.1 ms | 0.66x | 48.8 MB, 434762 allocs |
| runAnalysis x50 (1,120 result rows over 3 pages + 537 unmapped) | 38.5 ms | 149.3 ms | 138.6 ms | 114.7 ms | 82.9 ms | 0.47x | 60.9 MB, 265141 allocs |
