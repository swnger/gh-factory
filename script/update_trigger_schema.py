"""Refresh the embedded GitHub trigger contract from the public REST description."""
import json
from pathlib import Path
from urllib.request import urlopen

SOURCE = ("https://raw.githubusercontent.com/github/rest-api-description/main/"
          "descriptions/api.github.com/api.github.com.2026-03-10.json")
TARGET = Path(__file__).resolve().parents[1] / "internal/ofs/triggers.json"


def compact(value):
    if isinstance(value, dict):
        return {k: compact(v) for k, v in value.items()
                if k not in {"description", "example", "default"}}
    if isinstance(value, list):
        return [compact(v) for v in value]
    return value


if __name__ == "__main__":
    with urlopen(SOURCE) as response:
        api = json.load(response)
    create = api["paths"]["/agents/repos/{owner}/{repo}/automations"]["post"]
    schema = create["requestBody"]["content"]["application/json"]["schema"]["properties"]["triggers"]
    if "$ref" in schema:
        schema = api["components"]["schemas"][schema["$ref"].split("/")[-1]]
    # Share identical field definitions across events; keep the snapshot reviewable.
    schema = compact(schema)
    fields = {}
    for event, options in schema["properties"].items():
        for field, definition in options["properties"].items():
            key = field
            if field in fields and fields[field] != definition:
                key = event + "_" + field
            fields[key] = definition
            options["properties"][field] = {"$ref": "#/$defs/" + key}
    schema["$defs"] = fields
    with TARGET.open("w", encoding="utf-8", newline="\n") as f:
        json.dump(schema, f, indent=2)
        f.write("\n")
