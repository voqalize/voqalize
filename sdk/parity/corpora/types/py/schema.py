"""Write model_json_schema() of the named actions and events of a fixture
module. Regenerate with `make corpora` in sdk/parity (python/corpora.py).

    python schema.py <module> <Class>...
"""

import importlib
import json
import sys

module = importlib.import_module(sys.argv[1])
print(json.dumps({name: getattr(module, name).model_json_schema() for name in sys.argv[2:]}, indent=1))
