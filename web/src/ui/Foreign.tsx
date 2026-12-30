export function visible(value: string) {
  return value.replace(
    /[\p{Cc}\p{Cf}\p{Zl}\p{Zp}\p{Default_Ignorable_Code_Point}]/gu,
    (c) => `[U+${c.codePointAt(0)?.toString(16).toUpperCase().padStart(4, "0")}]`,
  );
}

export function Foreign({ value }: { value: string }) {
  return <bdi>{visible(value)}</bdi>;
}

export function pageTitle(section: string, organization?: string) {
  return [section, organization && visible(organization).replaceAll("|", "·"), "Ark"]
    .filter(Boolean)
    .join(" · ");
}
