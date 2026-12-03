# tools/

`gen_reference.py` generates SciPy reference trajectories into `tests/fixtures/reference/`.
It is a development tool and is NOT shipped in the app.

    python3 -m pip install -r tools/requirements.txt
    npm run ref:generate

`gen_rng_kat.py` writes known-answer vectors for the PRNG (an independent Python implementation) to `tests/fixtures/rng_kat.json`.

`crosscheck.py` re-solves scenarios with SciPy from CSV files exported from the app and prints the largest differences:

    python3 -I tools/crosscheck.py /some/folder/*.csv

The app icon is `build/icon.svg` / `build/icon.png`; the copy the build uses is `go/build/appicon.png`.
