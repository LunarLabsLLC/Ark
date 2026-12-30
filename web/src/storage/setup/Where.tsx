import { Form, Label, Radio, RadioGroup } from "react-aria-components";
import { Field, Submit } from "../../auth/Fields";
import { FormFields, storageAddress, useEntries } from "../../auth/resume";
import { addressError } from "../../ui/Feedback";
import type { Place } from "../credentials/CredentialForm";

export function Address({ value, help }: { value?: string; help: string }) {
  return (
    <Field
      name="address"
      label="Address"
      type="url"
      defaultValue={value}
      help={help}
      validate={(input) => (storageAddress.test(input.trim()) ? null : addressError)}
    />
  );
}

export function Where({ place, next }: { place?: Place; next: (where: Place) => void }) {
  const [restored] = useEntries("where");
  const [provider, ...suffix] = (place?.provider ?? "minio").split("-");
  return (
    <FormFields value={restored ?? {}}>
      <Form
        data-resume="where"
        onSubmit={(e) => {
          e.preventDefault();
          const data = new FormData(e.currentTarget);
          const read = (field: string) => String(data.get(field) ?? "").trim();
          next({
            name: read("name"),
            provider: [read("provider"), read("suffix")].filter(Boolean).join("-"),
            address: read("address"),
            bucket: read("bucket"),
            prefix: read("prefix"),
            region: read("region"),
            addressing: read("addressing") === "path" ? "path" : "virtual_host",
          });
        }}
      >
        <Field name="name" label="Storage name" maxLength={100} defaultValue={place?.name} autoFocus />
        <div className="pair">
          <RadioGroup name="provider" defaultValue={restored?.provider?.[0] ?? provider}>
            <Label>Provider</Label>
            <Radio value="minio">MinIO</Radio>
            <Radio value="versitygw">VersityGW</Radio>
            <Radio value="ceph">Ceph RGW</Radio>
          </RadioGroup>
          <Field
            name="suffix"
            label="Provider suffix (optional)"
            defaultValue={suffix.join("-")}
            isRequired={false}
            help="For minio-home, enter home."
            pattern="[a-z0-9]+(-[a-z0-9]+)*"
          />
        </div>
        <Address
          value={place?.address}
          help="An HTTPS address without a path, such as https://s3.example.com."
        />
        <div className="pair">
          <Field name="bucket" label="Bucket" defaultValue={place?.bucket} maxLength={63} />
          <Field
            name="prefix"
            label="Prefix (optional)"
            defaultValue={place?.prefix}
            isRequired={false}
            maxLength={512}
            help="End with / so a/ does not also include ab/."
          />
          <Field
            name="region"
            label="Region"
            defaultValue={place?.region ?? "us-east-1"}
            pattern="[a-z0-9\-]{1,50}"
          />
          <RadioGroup
            name="addressing"
            defaultValue={restored?.addressing?.[0] ?? place?.addressing ?? "path"}
          >
            <Label>Addressing</Label>
            <Radio value="path">Path</Radio>
            <Radio value="virtual_host">Virtual host</Radio>
          </RadioGroup>
        </div>
        <p>
          Ark can use a bucket that keeps versions and has no default retention. It checks both during the
          test.
        </p>
        <Submit label="Check owner" busy={false} />
      </Form>
    </FormFields>
  );
}
