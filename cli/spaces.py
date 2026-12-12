import argparse
import sys


def main():
    parser = argparse.ArgumentParser(prog="spaces", description="Maintain agent spaces")
    parser.add_argument("--version", action="version", version="spaces 0.1.0")
    parser.parse_args()
    parser.print_help()


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, OSError) as error:
        print(f"spaces: {error}", file=sys.stderr)
        sys.exit(2)
