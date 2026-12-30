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
import { FormFields } from "./resume";

export const SecretGeneration = createContext(0);

export function Field({
  label,
  help,
  autoFocus,
  ...props
}: TextFieldProps & { label: string; help?: string }) {
  const generation = useContext(SecretGeneration);
  const fields = useContext(FormFields);
  return (
    <TextField
      key={props.type === "password" ? generation : undefined}
      autoFocus={autoFocus && matchMedia("(pointer: fine)").matches}
      isRequired
      {...props}
      defaultValue={
        props.type !== "password" && props.name
          ? (fields[props.name]?.[0] ?? props.defaultValue)
          : props.defaultValue
      }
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
  const fields = useContext(FormFields);
  const values = props.name && !props.isDisabled ? fields[props.name] : undefined;
  return (
    <Checkbox
      className="consent"
      {...props}
      defaultSelected={values ? values.length > 0 : props.defaultSelected}
    >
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
