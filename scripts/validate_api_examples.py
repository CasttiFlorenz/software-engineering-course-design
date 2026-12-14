"""Validate API examples, references, unique operation IDs and UC coverage.

Requires PyYAML and jsonschema. Run from any working directory.
"""
from pathlib import Path
import yaml
from jsonschema import Draft7Validator, FormatChecker

BASE = Path(__file__).resolve().parents[1] / 'docs/design/api'
DOCS = {}

def document(path):
    path = path.resolve()
    if path not in DOCS:
        DOCS[path] = yaml.safe_load(path.read_text(encoding='utf-8'))
    return DOCS[path]

def resolve(value, path):
    if isinstance(value, list):
        return [resolve(v, path) for v in value]
    if not isinstance(value, dict):
        return value
    if '$ref' in value:
        file, _, pointer = value['$ref'].partition('#')
        target = (path.parent / file).resolve() if file else path
        node = document(target)
        for token in pointer.lstrip('/').split('/') if pointer else []:
            node = node[token.replace('~1', '/').replace('~0', '~')]
        return resolve(node, target)
    node = {k: resolve(v, path) for k, v in value.items()}
    # OpenAPI 3.0 nullable is equivalent to a union with null for this validator.
    if node.pop('nullable', False) and isinstance(node.get('type'), str):
        node['type'] = [node['type'], 'null']
    return node

def check_examples(node, location):
    global count
    if isinstance(node, list):
        for i, value in enumerate(node):
            check_examples(value, f'{location}/{i}')
    elif isinstance(node, dict):
        if 'schema' in node and isinstance(node.get('examples'), dict):
            validator = Draft7Validator(node['schema'], format_checker=FormatChecker())
            for name, example in node['examples'].items():
                if 'value' in example:
                    errors = list(validator.iter_errors(example['value']))
                    assert not errors, f'{location}/{name}: ' + '; '.join(e.message for e in errors)
                    count += 1
        for key, value in node.items():
            check_examples(value, f'{location}/{key}')

count = 0
entry = resolve(document(BASE / 'openapi.yaml'), BASE / 'openapi.yaml')
ids, covered = set(), set()
for path, item in entry['paths'].items():
    for method, operation in item.items():
        if method not in {'get', 'post', 'put', 'patch', 'delete'}:
            continue
        oid = operation['operationId']
        assert oid not in ids, f'duplicate operationId: {oid}'
        ids.add(oid)
        covered.update(t for t in operation['x-traceability'] if t.startswith('UC-'))
check_examples(entry, 'openapi')
assert covered == {f'UC-{n:02}' for n in range(1, 24)}, covered
print(f'Validated {len(ids)} operations, {count} examples, UC-01 through UC-23 and all external references.')
