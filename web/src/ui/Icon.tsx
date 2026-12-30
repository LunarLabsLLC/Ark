import type { IconName } from "../../scripts/icons";

export function Icon({
  name,
  weight = "regular",
}: {
  name: IconName;
  weight?: "regular" | "fill" | "duotone";
}) {
  return (
    <svg aria-hidden="true" className="icon" viewBox="0 0 256 256">
      <use href={`/icons.svg#${name}-${weight}`} />
    </svg>
  );
}
