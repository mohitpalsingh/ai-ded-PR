"""One engine per review, one isolated conversation per request."""
import json
import os
import sys

# Keep native runtime diagnostics out of the response stream.
output = os.fdopen(os.dup(1), "w", encoding="utf-8")
os.dup2(2, 1)

import litert_lm as lm


def reply(**fields):
    print(json.dumps(fields), file=output, flush=True)


# The multi-context E2B bundle also has 4K, 12K, 16K and 32K graphs.
# Avoid compiling graphs the reviewer's 8K context never needs.
signatures = None
if os.path.basename(sys.argv[1]) == "gemma-4-E2B-it_coreai_4k_32k.litertlm":
    signatures = ["prefill_128_cache_" + sys.argv[2], "decode_cache_" + sys.argv[2]]

with lm.Engine(selected_signatures=signatures, model_path=sys.argv[1], backend=lm.Backend.NPU(),
               max_num_tokens=int(sys.argv[2]), cache_dir=sys.argv[3]) as engine:
    reply(ready=True)
    for line in sys.stdin.buffer:
        request = json.loads(line)
        system, user = request["messages"]
        try:
            with engine.create_conversation(
                system_message=system["content"],
                sampler_config=lm.SamplerConfig(temperature=request["temperature"]),
                max_output_tokens=request["max_tokens"],
            ) as conversation:
                reply(text=str(conversation.send_message(user["content"])))
        except Exception as exc:
            # Do not copy prompts or model output into logs.
            reply(error=type(exc).__name__)
