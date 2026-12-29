import pathlib
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))

from art import banners, icons, logos, vectors


def main():
    logos.export()
    icons.export()
    banners.export()
    vectors.check_sizes()
    icons.check_containers()


if __name__ == "__main__":
    main()
