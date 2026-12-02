| Operation | JavaScript | Go | Go vs JS | Go memory per op |
| --- | ---: | ---: | ---: | ---: |
| validateFetchRequest x120 (120 cases x 100 rounds = 12,000 calls) | 25.2 ms | 17.3 ms | 1.5x | 73.8 MB, 243247 allocs |
| cacheKey x10000 (5 KB body) (10,000 SHA-256 keys) | 30.2 ms | 25.7 ms | 1.2x | 58.6 MB, 79900 allocs |
| disk write x2000 (2,000 entries, 5 KB each, with description files) | 1597.1 ms | 822.2 ms | 1.9x | 39.1 MB, 92207 allocs |
| disk read x2000 (2,000 reads) | 270.6 ms | 216.8 ms | 1.2x | 23.2 MB, 22043 allocs |
| disk list (2000 entries) (reads 2,000 small description files) | 270.4 ms | 206.7 ms | 1.3x | 4.4 MB, 35988 allocs |
| disk removeOwner (40 entries) (scan 2,000 description files, delete 40) | 300.1 ms | 216.2 ms | 1.4x | 3.7 MB, 36237 allocs |
| fetch network x300 (sequential) (300 requests, 5 KB JSON, no caching) | 46.9 ms | 19.3 ms | 2.4x | 11.6 MB, 39007 allocs |
| fetch network x300 (20 at once) (300 requests in batches of 20) | 30.1 ms | 12.2 ms | 2.5x | 12.2 MB, 40342 allocs |
| fetch cache hits x300 (300 fresh cache hits) | 124.9 ms | 125.5 ms | 1.0x | 6.8 MB, 21535 allocs |
