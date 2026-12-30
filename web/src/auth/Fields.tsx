import { createContext, useContext } from "react";
import {
  Button,
  Checkbox,
  type CheckboxProps,
  FieldError,
  Input,
  Label,
  Text,
  TextField,
  type TextFieldProps,
} from "react-aria-components";
import { Icon } from "../ui/Icon";

export const SecretGeneration = createContext(0);

export function Field({
  label,
  help,
  autoFocus,
  ...props
}: TextFieldProps & { label: string; help?: string }) {
  const generation = useContext(SecretGeneration);
  return (
    <TextField
      key={props.type === "password" ? generation : undefined}
      autoFocus={autoFocus && matchMedia("(pointer: fine)").matches}
      isRequired
      {...props}
      className="field"
    >
      <Label>{label}</Label>
      <Input spellCheck={false} />
      {help && <Text slot="description">{help}</Text>}
      <FieldError />
    </TextField>
  );
}

export function Submit({ label, busy, danger }: { label: string; busy: boolean; danger?: boolean }) {
  return (
    <Button type="submit" className={danger ? "destructive" : "primary"} isPending={busy}>
      {label}
      {busy ? <span className="spinner" /> : !danger && <Icon name="forward" />}
    </Button>
  );
}

export function Check({ children, ...props }: CheckboxProps) {
  return (
    <Checkbox className="consent" {...props}>
      {(state) => (
        <>
          <span className="check" aria-hidden="true">
            <Icon name="check" />
          </span>
          <span>{typeof children === "function" ? children(state) : children}</span>
        </>
      )}
    </Checkbox>
  );
}
