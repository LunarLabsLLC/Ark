import { Button } from "react-aria-components";
import { Icon } from "./Icon";

const root = document.documentElement;
const system = matchMedia("(prefers-color-scheme: dark)");

function apply() {
  root.dataset.theme = localStorage.getItem("ark.theme") ?? (system.matches ? "dark" : "light");
  root.dataset.density = localStorage.getItem("ark.density") ?? "normal";
}

apply();
system.addEventListener("change", apply);
window.addEventListener("storage", apply);

export function changeTheme() {
  localStorage.setItem("ark.theme", root.dataset.theme === "dark" ? "light" : "dark");
  apply();
}

export function changeDensity() {
  localStorage.setItem("ark.density", root.dataset.density === "compact" ? "normal" : "compact");
  apply();
}

export function ThemeButton() {
  return (
    <Button className="quiet" aria-label="Switch theme" onPress={changeTheme}>
      <Icon name="theme" />
    </Button>
  );
}
