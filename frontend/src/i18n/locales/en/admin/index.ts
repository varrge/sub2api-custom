import overview from './overview'
import channels from './channels'
import accounts from './accounts'
import resources from './resources'
import ops from './ops'
import settings from './settings'
import audit from './audit'
import ipBans from './ipBans'
import promptAudit from './promptAudit'
import plugins from './plugins'
import agents from './agents'

export default {
  ...overview,
  ...channels,
  ...accounts,
  ...resources,
  ...ops,
  ...settings,
  ...audit,
  ...ipBans,
  ...promptAudit,
  ...plugins,
  ...agents,
}
