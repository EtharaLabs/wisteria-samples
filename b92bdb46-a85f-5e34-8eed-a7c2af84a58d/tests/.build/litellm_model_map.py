"""Turn off native structured output for the judge model in litellm's packaged price map.

Anthropic's API refuses litellm's output_format field for claude-sonnet-5-5 with HTTP 400, and
litellm sends that field only when its model map says the model supports it. The verifier reads
the packaged map alone (LITELLM_LOCAL_MODEL_COST_MAP), so this edit is made once at image build
time and checked again from disk. Run as a build-context file rather than a heredoc, because
Kaniko drops heredoc bodies.
"""

import json

PATH = "/opt/rewardkit/site/litellm/model_prices_and_context_window_backup.json"
MODEL = "claude-sonnet-5-5"
FIELD = "supports_native_structured_output"

with open(PATH, encoding="utf-8") as handle:
    data = json.load(handle)

entry = data[MODEL]
if entry.get(FIELD) is not True:
    raise SystemExit(f"{MODEL}.{FIELD} is {entry.get(FIELD)!r}, not True; the map has moved")
entry[FIELD] = False

with open(PATH, "w", encoding="utf-8") as handle:
    json.dump(data, handle, indent=4)
    handle.write("\n")

with open(PATH, encoding="utf-8") as handle:
    if json.load(handle)[MODEL][FIELD] is not False:
        raise SystemExit(f"{MODEL}.{FIELD} is still set after the edit")

print(f"litellm model map: {MODEL}.{FIELD} is now false")
