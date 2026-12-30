import type { ReactNode } from "react";
import primary from "../../../packages/brand/logo/mark/primary.svg";
import reverse from "../../../packages/brand/logo/mark/reverse.svg";
import { ThemeButton } from "./Appearance";
import "./stage.css";

export function Stage({
  children,
  tools,
  wide,
}: {
  children?: ReactNode;
  tools?: ReactNode;
  wide?: boolean;
}) {
  return (
    <main className={wide ? "stage wide" : "stage"}>
      <div className="arch" aria-hidden="true">
        <i />
        <i />
        <i />
      </div>
      <div className="stage-tools">{tools ?? <ThemeButton />}</div>
      <section>
        <div className="rook">
          <img className="light-mark" src={primary} alt="Ark" width="56" height="56" />
          <img className="dark-mark" src={reverse} alt="Ark" width="56" height="56" />
        </div>
        {children}
      </section>
    </main>
  );
}
