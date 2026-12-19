import http from "k6/http";
import { check } from "k6";
import { SharedArray } from "k6/data";
import { Counter } from "k6/metrics";

const config = JSON.parse(open("/scripts/tokens.json"));
const tokens = new SharedArray("tokens", function () {
  return config.tokens;
});

const enrolledCreated = new Counter("krs_enrolled_201");
const quotaConflict = new Counter("krs_conflict_409");
const serverErrors = new Counter("krs_server_error_5xx");

export const options = {
  scenarios: {
    krs_race_500: {
      executor: "per-vu-iterations",
      vus: 500,
      iterations: 1,
      maxDuration: "60s",
    },
  },
  thresholds: {
    krs_enrolled_201: [`count==${config.quota}`],
    krs_conflict_409: [`count==${tokens.length - config.quota}`],
    krs_server_error_5xx: ["count==0"],
  },
};

export default function () {
  const idx = (__VU - 1) % tokens.length;
  const token = tokens[idx];
  const baseUrl = __ENV.API_BASE_URL || "http://api:8080";

  const payload = JSON.stringify({
    term_id: config.term_id,
    class_section_ids: [config.class_section_id],
  });

  const res = http.post(`${baseUrl}/api/v1/krs/submit`, payload, {
    headers: {
      "Content-Type": "application/json",
      Authorization: `Bearer ${token}`,
      "X-Tenant-Code": config.tenant_code,
    },
    timeout: "30s",
  });

  if (res.status === 201) {
    enrolledCreated.add(1);
  } else if (res.status === 409) {
    quotaConflict.add(1);
  } else if (res.status >= 500 || res.status === 0) {
    serverErrors.add(1);
    console.error(`VU ${__VU}: unexpected status ${res.status} body=${res.body}`);
  }

  check(res, {
    "status is 201 or 409": (r) => r.status === 201 || r.status === 409,
  });
}
