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
      {...props}
      autoFocus={autoFocus && matchMedia("(pointer: fine)").matches}
      isRequired
      className="field"
    >
      <Label>{label}</Label>
      <Input spellCheck={false} />
      {help && <Text slot="description">{help}</Text>}
      <FieldError />
    </TextField>
  );
}

export function Submit({ label, busy }: { label: string; busy: boolean }) {
  return (
    <Button type="submit" className="primary" isPending={busy}>
      {label}
      {busy ? <span className="spinner" /> : <Icon name="forward" />}
    </Button>
  );
}
