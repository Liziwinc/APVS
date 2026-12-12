# Worker benchmark

Medians over measured runs (warm-up excluded).

| workers | OMP_NUM_THREADS | runs | median upload ms | median processing ms | median batch ms | median avg duration_ms | failed / total |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 1 | 3 | 7092 | 12268 | 19049 | 10.0 | 0 / 300 |
| 1 | 4 | 3 | 5883 | 12744 | 18627 | 7.35 | 0 / 300 |
| 3 | 4 | 3 | 6389 | 3602 | 9951 | 4.54 | 0 / 300 |
