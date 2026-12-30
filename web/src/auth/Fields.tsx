import {
  Button,
  FieldError,
  Input,
  Label,
  Text,
  TextField,
  type TextFieldProps,
} from "react-aria-components";
import { Icon } from "../ui/Icon";

export function Field({
  label,
  help,
  autoFocus,
  ...props
}: TextFieldProps & { label: string; help?: string }) {
  return (
    <TextField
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
