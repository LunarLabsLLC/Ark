import { Link, useNavigate } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import {
  Button,
  Dialog,
  DialogTrigger,
  Focusable,
  Input,
  ListBox,
  ListBoxItem,
  Modal,
  ModalOverlay,
  Popover,
  SearchField,
  Tooltip,
  TooltipTrigger,
} from "react-aria-components";
import type { Organization } from "../api/client";
import { Foreign, visible } from "../ui/Foreign";
import { Icon } from "../ui/Icon";
import { type Page, pagePath } from "./pages";

type NavigationProps = { pages: Page[]; current: Page; org?: Organization };

function Filter({ label, onChange }: { label: string; onChange: (query: string) => void }) {
  return (
    <SearchField aria-label={label} onChange={onChange} autoFocus>
      <Icon name="search" />
      <Input placeholder={`${label}…`} autoComplete="off" />
    </SearchField>
  );
}

export function Switcher({ items, org }: { items: Organization[]; org: Organization }) {
  const navigate = useNavigate();
  const [filter, setFilter] = useState("");
  return (
    <DialogTrigger onOpenChange={() => setFilter("")}>
      <Button className="switcher" aria-label={`Switch organization, ${visible(org.name)}`}>
        <Foreign value={org.name} />
        <span className="chevron" />
      </Button>
      <Popover placement="bottom start">
        <Dialog aria-label="Switch organization">
          {({ close }) => (
            <>
              {items.length > 7 && <Filter label="Find an organization" onChange={setFilter} />}
              <ListBox
                aria-label="Organizations"
                selectionMode="single"
                selectedKeys={[org.id]}
                onSelectionChange={(keys) => {
                  const id = keys !== "all" && Array.from(keys)[0];
                  if (id) {
                    close();
                    void navigate({ to: "/o/$org/overview", params: { org: id } });
                  }
                }}
                disallowEmptySelection
                renderEmptyState={() => "No organizations match."}
              >
                {items
                  .filter((item) => visible(item.name).toLowerCase().includes(filter.toLowerCase()))
                  .map((item) => (
                    <ListBoxItem key={item.id} id={item.id} textValue={visible(item.name)} className="option">
                      <Icon name="organization" />
                      <Foreign value={item.name} />
                    </ListBoxItem>
                  ))}
              </ListBox>
            </>
          )}
        </Dialog>
      </Popover>
    </DialogTrigger>
  );
}

export function Navigation({ pages, current, org, close }: NavigationProps & { close?: () => void }) {
  return (
    <nav aria-label="Main">
      {pages.map((page) => (
        <TooltipTrigger key={page.name} delay={300}>
          <Focusable>
            <Link
              to={pagePath(page, org)}
              params={{ org: org?.id }}
              aria-label={page.title}
              data-page={page.name}
              aria-current={current === page ? "page" : undefined}
              onClick={close}
            >
              <Icon name={page.name} weight={current === page ? "fill" : "regular"} />
              <span>{page.title}</span>
            </Link>
          </Focusable>
          <Tooltip placement="right">{page.title}</Tooltip>
        </TooltipTrigger>
      ))}
    </nav>
  );
}

export function MobileNav(props: NavigationProps) {
  return (
    <DialogTrigger>
      <Button className="quiet phone" aria-label="Open navigation">
        <Icon name="menu" />
      </Button>
      <ModalOverlay isDismissable className="react-aria-ModalOverlay drawer">
        <Modal>
          <Dialog aria-label="Navigation">
            {({ close }) => (
              <>
                <div className="sheet-header">
                  <strong>Ark</strong>
                  <Button className="quiet" onPress={close}>
                    Close
                  </Button>
                </div>
                <Navigation {...props} close={close} />
              </>
            )}
          </Dialog>
        </Modal>
      </ModalOverlay>
    </DialogTrigger>
  );
}

export function Palette({ pages, org }: NavigationProps) {
  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState("");
  const navigate = useNavigate();
  useEffect(() => {
    function keydown(event: KeyboardEvent) {
      if (
        (event.ctrlKey || event.metaKey) &&
        event.key.toLowerCase() === "k" &&
        !document.querySelector('[role="dialog"]')
      ) {
        event.preventDefault();
        setOpen(true);
      }
    }
    document.addEventListener("keydown", keydown);
    return () => document.removeEventListener("keydown", keydown);
  }, []);
  return (
    <DialogTrigger
      isOpen={open}
      onOpenChange={(value) => {
        setOpen(value);
        setSearch("");
      }}
    >
      <Button className="palette-trigger" aria-label="Find a page">
        <Icon name="search" />
        <span>Find a page</span>
        <kbd>{navigator.platform.includes("Mac") ? "⌘" : "Ctrl"} K</kbd>
      </Button>
      <ModalOverlay isDismissable>
        <Modal>
          <Dialog aria-label="Find a page">
            {({ close }) => (
              <>
                <Filter label="Find a page" onChange={setSearch} />
                <ListBox
                  aria-label="Pages"
                  renderEmptyState={() => "No pages match."}
                  onAction={(path) => {
                    close();
                    void navigate({ to: String(path), params: { org: org?.id } });
                  }}
                >
                  {pages
                    .filter((page) => page.title.toLowerCase().includes(search.trim().toLowerCase()))
                    .map((page) => (
                      <ListBoxItem
                        key={page.name}
                        id={pagePath(page, org)}
                        textValue={page.title}
                        className="option"
                      >
                        <Icon name={page.name} />
                        {page.title}
                      </ListBoxItem>
                    ))}
                </ListBox>
              </>
            )}
          </Dialog>
        </Modal>
      </ModalOverlay>
    </DialogTrigger>
  );
}
