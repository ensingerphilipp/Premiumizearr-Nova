<script>
  import {
    Row,
    Column,
    Button,
    TextInput,
    Modal,
    FormGroup,
    Dropdown,
    Form,
    Checkbox,
    Toggle,
  } from "carbon-components-svelte";
  import {
    Save,
    CheckmarkFilled,
    AddFilled,
    TrashCan,
    HelpFilled,
    MisuseOutline,
    WatsonHealthRotate_360,
  } from "carbon-icons-svelte";
  import { CalculateAPIPath } from "../Utilities/web_root";

  let config = {
    BlackholeDirectory: "",
    PollBlackholeDirectory: false,
    PollBlackholeIntervalMinutes: 10,
    DownloadsDirectory: "",
    TransferDirectory: "",
    BindIP: "",
    BindPort: "",
    WebRoot: "",
    SimultaneousDownloads: 0,
    MaxActivePremiumizeTransfers: 20,
    MinFairUsePoints: 0,
    DownloadSpeedLimit: 100,
    EnableTlsCheck: false,
    TransferOnlyMode: false,
    EnableArrSubfolders: false,
    Arrs: [],
  };
  const ERR_SAVE = "Error Saving Config";
  const ERR_LOAD = "Error Loading Config";
  const ERR_TEST = "Error Testing *arr client";
  
  // Numeric inputs that must hold a finite number before saving. A cleared
  // type="number" input binds null, which the backend decodes into the zero
  // value and would silently save 0 (issue #89). The grace period input is
  // exempt: clearing it is the documented way to reset it to the default.
  // Server-side counterpart: numericConfigFields in

  // internal/service/web_service_config_routes.go.
  const numericFields = [
    ["ArrHistoryUpdateIntervalSeconds", "Arr Update History Interval (seconds)"],
    ["PollBlackholeIntervalMinutes", "Poll Blackhole Interval Minutes"],
    ["SimultaneousDownloads", "Simultaneous Downloads"],
    ["MaxActivePremiumizeTransfers", "Maximum Active Premiumize Transfers"],
    ["MinFairUsePoints", "Fair-Use Reserve (points)"],
    ["DownloadSpeedLimit", "SpeedLimit per Download in Megabytes / s"],
  ];

  function invalidNumericFields() {
    return numericFields.filter(([key]) => {
      const value = config[key];
      return value === null || value === undefined || value === "" || !Number.isFinite(Number(value));
    });
  }
  
  function slugify(value) {
    return value.toLowerCase().replace(/[^a-z0-9]+/g, "-");
  }

  function trimSlugEdges(value) {
    return value.replace(/^-+|-+$/g, "");
  }
  
  let arrTesting = [];
  let arrTestIcons = [];
  let arrTestKind = [];

  let inputDisabled = true;

  let errorModal = false;
  let errorTitle = ERR_SAVE;
  let errorMessage = "";
  let restartRequiredModal = false;
  let restartRequiredMessage = "";

  let saveIcon = Save;

  function getConfig() {
    inputDisabled = true;
    fetch(CalculateAPIPath("api/config"))
      .then((response) => response.json())
      .then((data) => {
        if (Array.isArray(data.Arrs)) {
          for (let i = 0; i < data.Arrs.length; i++) {
            SetTestArr(i, HelpFilled, "secondary", false);
          }
        }

        config = data;
        // Defensively normalize a non-array Arrs: the server is now fixed
        // to always emit an array, and this guards against a future
        // regression or a malformed payload.
        if (!Array.isArray(config.Arrs)) {
          config.Arrs = [];
        }
        inputDisabled = false;
      })
      .catch((error) => {
        console.error("Error: ", error);
        errorTitle = ERR_LOAD;
        errorMessage =
          "Failed to load the config from the daemon (it may be unreachable or restarting). " +
          "Reload the page to retry. Inputs stay disabled to avoid overwriting the config with defaults.";
        errorModal = true;
      });
  }

  function submit() {
    const invalidFields = invalidNumericFields();
    if (invalidFields.length > 0) {
      errorTitle = ERR_SAVE;
      errorMessage =
        "The following fields must contain a number: " +
        invalidFields.map(([, label]) => label).join(", ");
      errorModal = true;
      return;
    }
    inputDisabled = true;
    // The grace period input is a DOM string; the strict Go config
    // decoder rejects strings, so coerce it to an integer before
    // serializing (empty or invalid input becomes 0, which the server
    // treats as "unset").
    const gracePeriod = parseInt(config.ErroredTransferDeleteGracePeriodSeconds, 10);
    config.ErroredTransferDeleteGracePeriodSeconds = Number.isNaN(gracePeriod) ? 0 : gracePeriod;
    fetch(CalculateAPIPath("api/config"), {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
      },
      body: JSON.stringify(config),
    })
      .then((response) => response.json())
      .then((data) => {
        if (data.succeeded) {
          saveIcon = CheckmarkFilled;
          getConfig();
          setTimeout(() => {
            saveIcon = Save;
          }, 1000);
        } else {
          errorMessage = data.status;
          errorTitle = ERR_SAVE;
          errorModal = true;
          getConfig();
        }
      })
      .catch((error) => {
        console.error("Error: ", error);
        errorTitle = ERR_SAVE;
        errorMessage = error;
        errorModal = true;
        setTimeout(() => {
          getConfig();
        }, 1500);
      });
  }

  function AddArr() {
    // Skip names already in use: the length+1 counter can collide after
    // a row deletion (e.g. rows [1,2] -> delete 1 -> next is "new-arr-2").
    const used = new Set(config.Arrs.map((a) => a.Name));
    let n = config.Arrs.length + 1;
    while (used.has(`new-arr-${n}`)) {
      n++;
    }
    config.Arrs.push({
      Name: `new-arr-${n}`,
      URL: "http://127.0.0.1:1234",
      APIKey: "xxxxxxxx",
      Type: "Sonarr",
    });
    //Force re-paint
    config.Arrs = [...config.Arrs];
  }

  function RemoveArr(index) {
    config.Arrs.splice(index, 1);
    //Force re-paint
    config.Arrs = [...config.Arrs];
  }

  function TestArr(index) {
    SetTestArr(index, WatsonHealthRotate_360, "secondary", true);

    fetch(CalculateAPIPath("api/testArr"), {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
      },
      body: JSON.stringify(config.Arrs[index]),
    })
      .then((response) => response.json())
      .then((data) => {
        if (data.succeeded) {
          SetTestArr(index, CheckmarkFilled, "primary", false);
          ResetArrTestDelayed(index, 10);
        } else {
          SetTestArr(index, MisuseOutline, "danger", false);
          ResetArrTestDelayed(index, 5);
          errorTitle = ERR_TEST;
          errorMessage = data.status;
          errorModal = true;
        }
      })
      .catch((error) => {
        console.error("Error: ", error);
        SetTestArr(index, MisuseOutline, "danger", false);
        ResetArrTestDelayed(index, 5);
        errorTitle = ERR_TEST;
        errorMessage = error;
        errorModal = true;
      });
  }

  function UntestArr(index) {
    SetTestArr(index, HelpFilled, "secondary", false);
  }

  function SetTestArr(index, icon, kind, testing) {
    arrTesting[index] = testing;
    arrTestIcons[index] = icon;
    arrTestKind[index] = kind;

    arrTesting = [...arrTesting];
    arrTestIcons = [...arrTestIcons];
    arrTestKind = [...arrTestKind];
  }

  function ResetArrTestDelayed(index, seconds) {
    setTimeout(() => {
      SetTestArr(index, HelpFilled, "secondary", false);
    }, 1000 * seconds);
  }

  function handleRestartRequiredToggle() {
    restartRequiredMessage = "The daemon needs to be restart for this change to take effect! "
    restartRequiredModal = true;
  }

  getConfig();
</script>

<main>
  <Row>
    <Column>
      <h4>*Arr Settings</h4>
      <FormGroup>
        <TextInput
          type="number"
          disabled={inputDisabled}
          labelText="Arr Update History Interval (seconds)"
          bind:value={config.ArrHistoryUpdateIntervalSeconds}
        />
        <TextInput
          type="number"
          disabled={inputDisabled}
          labelText="Errored Transfer Delete Grace Period (seconds)"
          bind:value={config.ErroredTransferDeleteGracePeriodSeconds}
        />
        {#if config.Arrs !== undefined}
          {#each config.Arrs as arr, i}
            <h5>- {arr.Name ? arr.Name : i}</h5>
            <FormGroup>
              <TextInput
                labelText="Name"
                bind:value={arr.Name}
                disabled={inputDisabled}
                on:input={() => {
                  UntestArr(i);
                }}
                on:blur={() => {
                  // Normalize on blur, not on input: rewriting the bound
                  // value while typing moves the caret. Only while the
                  // per-Arr subfolders feature is on: the slug form is
                  // only meaningful for it.
                  if (config.EnableArrSubfolders) {
                    arr.Name = trimSlugEdges(slugify(arr.Name));
                  }
                }}
              />
              <TextInput
                labelText="URL"
                bind:value={arr.URL}
                disabled={inputDisabled}
                on:input={() => {
                  UntestArr(i);
                }}
              />
              <TextInput
                labelText="APIKey"
                bind:value={arr.APIKey}
                disabled={inputDisabled}
                on:input={() => {
                  UntestArr(i);
                }}
              />
              <Dropdown
                titleText="Type"
                selectedId={arr.Type}
                on:select={(e) => {
                  config.Arrs[i].Type = e.detail.selectedId;
                  UntestArr(i);
                }}
                items={[
                  { id: "Sonarr", text: "Sonarr" },
                  { id: "Radarr", text: "Radarr" },
                  { id: "Lidarr", text: "Lidarr" }
                ]}
                disabled={inputDisabled}
              />
              <Button
                style="margin-top: 10px;"
                on:click={() => {
                  RemoveArr(i);
                }}
                kind="danger"
                icon={TrashCan}
                iconDescription="Delete Arr"
              />
              <Button
                style="margin-top: 10px;"
                on:click={() => {
                  TestArr(i);
                }}
                disabled={arrTesting[i]}
                kind={arrTestKind[i]}
                icon={arrTestIcons[i]}
              >
                Test
              </Button>
            </FormGroup>
          {/each}
        {/if}
      </FormGroup>
      <Button on:click={AddArr} disabled={inputDisabled} icon={AddFilled}>
        Add Arr
      </Button>
    </Column>
    <Column>
      <h4>Premiumize.me Settings</h4>
        <FormGroup>
          <TextInput
            disabled={inputDisabled}
            labelText="API Key"
            bind:value={config.PremiumizemeAPIKey}
            on:change={handleRestartRequiredToggle}
          />
          <TextInput
            disabled={inputDisabled}
            labelText="Premiumize Transfer Directory"
            bind:value={config.TransferDirectory}
          />
        </FormGroup>
      <h4>Directory Settings</h4>
      <FormGroup>
        <TextInput
          disabled={inputDisabled}
          labelText="Blackhole Directory"
          bind:value={config.BlackholeDirectory}
        />
        <Toggle
          disabled={inputDisabled}
          bind:toggled={config.PollBlackholeDirectory}
          labelText="Poll Blackhole Directory"
          on:change={handleRestartRequiredToggle}
        />
        <TextInput
          type="number"
          disabled={inputDisabled}
          labelText="Poll Blackhole Interval Minutes"
          bind:value={config.PollBlackholeIntervalMinutes}
          on:change={handleRestartRequiredToggle}
        />
      </FormGroup>
      <FormGroup>
        <TextInput
          disabled={inputDisabled}
          labelText="Download Directory"
          bind:value={config.DownloadsDirectory}
        />
      </FormGroup>
      <h4>Web Server Settings</h4>
      <FormGroup>
        <TextInput
          disabled={inputDisabled}
          labelText="Bind IP"
          bind:value={config.BindIP}
        />
        <TextInput
          disabled={inputDisabled}
          labelText="Bind Port"
          bind:value={config.BindPort}
        />
        <TextInput
          disabled={inputDisabled}
          labelText="Web Root"
          bind:value={config.WebRoot}
        />
      </FormGroup>
      <h4>Download Settings</h4>
      <FormGroup>
        <Toggle
          disabled={inputDisabled}
          bind:toggled={config.TransferOnlyMode}
          labelText="Transfer-Only-Mode (disable downloading from Cloud)"
        />
        <Toggle
          disabled={inputDisabled}
          bind:toggled={config.EnableTlsCheck}
          labelText="Check TLS-Certificate at Download (enabling can break certain CDNs)"
        />
        <Toggle
          disabled={inputDisabled}
          bind:toggled={config.EnableArrSubfolders}
          labelText="Use per-Arr subfolders (Blackhole/Downloads/premiumize.me), based on each Arr's Name"
        />
        <TextInput
          type="number"
          min={1}
          disabled={inputDisabled}
          labelText="Maximum Active Premiumize Transfers"
          helperText="Counts every active transfer on the account, including manually added ones - keep it below your Premiumize limit for headroom for manual transfers."
          bind:value={config.MaxActivePremiumizeTransfers}
        />
        <TextInput
          type="number"
          min={0}
          disabled={inputDisabled}
          labelText="Fair-Use Reserve (points)"
          helperText="No new download starts while your Premiumize fair-use points (regular + booster) are below this value; running downloads and cloud transfers continue. 1 point is about 1 GB. 0 disables the reserve."
          bind:value={config.MinFairUsePoints}
        />
        <TextInput
          type="number"
          disabled={inputDisabled}
          labelText="Simultaneous Downloads"
          bind:value={config.SimultaneousDownloads}
        />
        <TextInput
          type="number"
          disabled={inputDisabled}
          labelText="SpeedLimit per Download in Megabytes / s"
          bind:value={config.DownloadSpeedLimit}
        />
      </FormGroup>
      <Button on:click={submit} icon={saveIcon} disabled={inputDisabled}
        >Save</Button
      >
    </Column>
  </Row>
</main>

<Modal
  bind:open={errorModal}
  on:open={errorModal}
  passiveModal
  modalHeading={errorTitle}
  on:close={() => {
    errorModal = false;
  }}
>
  <p>{errorMessage}</p>
</Modal>

<Modal
  bind:open={restartRequiredModal}
  passiveModal
  modalHeading="Restart Required!"
  on:close={() => {
    restartRequiredModal = false;
  }}
>
  <p>{restartRequiredMessage}</p>
</Modal>
<!-- 

{() => {
                  console.log(testStatus.get(i));
                  if (testStatus.get(i) == undefined)
                    return "secondary";
                  
                    if (testStatus.get(i) === 3) {
                    return "danger";
                  } else {
                    return "secondary";
                  }
                }}

-->
