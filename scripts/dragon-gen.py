"""Generate one DragonCanFly meme PNG and print its path as JSON.

The dragonfly package lives outside the plugin, so the plugin calls this
script with PYTHONPATH pointing at that checkout and its own venv interpreter.
"""
import argparse
import json
from pathlib import Path


def main() -> None:
    parser = argparse.ArgumentParser(prog="dragon-gen")
    parser.add_argument("text", help="文本，用于选图并生成带字表情包")
    parser.add_argument("--data-dir", default=None, help="图库/数据目录")
    parser.add_argument("--out-dir", default=None, help="输出目录")
    args = parser.parse_args()

    from qq_agent_extras.dragonfly.engine import TextToDragon

    engine = TextToDragon(data_dir=args.data_dir)
    out = engine.make_meme(args.text, out_dir=Path(args.out_dir) if args.out_dir else None)
    print(json.dumps({"path": str(out)}, ensure_ascii=False))


if __name__ == "__main__":
    main()
