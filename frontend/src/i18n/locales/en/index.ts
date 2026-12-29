import activityCampaigns from './activityCampaigns'
import voting from './voting'
import votingEntry from './votingEntry'
import tutorial from './tutorial'
import activityLeaderboard from './activityLeaderboard'
import luckyBox from './luckyBox'
import shakeAdmin from './shakeAdmin'
import groupBuy from './groupBuy'
import adminAccessKeys from './adminAccessKeys'
import mcp from './mcp'
import landing from './landing'
import common from './common'
import dashboard from './dashboard'
import channelMonitorV2 from './channelMonitorV2'
import batchImage from './batchImage'
import imageGeneration from './imageGeneration'
import videoGeneration from './videoGeneration'
import supportTickets from './supportTickets'
import modelKeyAccess from './modelKeyAccess'
import agent from './agent'
import admin from './admin'
import misc from './misc'
import enterpriseNav from './enterpriseNav'
import enterpriseAdmin from './enterpriseAdmin'
import enterprisePlaza from './enterprisePlaza'
import enterpriseExport from './enterpriseExport'
import enterprisePayment from './enterprisePayment'

export default {
  ...invitations,
  voting,
  votingEntry,
  tutorial,
  sharedCredit,
  ...activityLeaderboard,
  ...luckyBox,
  ...shakeAdmin,
  ...activityCampaigns,
  activityCampaignsNav: 'Double Eleven',
  activityCampaignsDescription: 'Check in and take a fun quiz for cards',
  ...groupBuy,
  adminAccessKeys,
  mcp,
  ...landing,
  ...common,
  ...dashboard,
  ...channelMonitorV2,
  ...batchImage,
  ...imageGeneration,
  ...videoGeneration,
  ...supportTickets,
  ...modelKeyAccess,
  ...agent,
  admin,
  ...misc,
  ...enterpriseNav,
  ...enterpriseAdmin,
  ...enterprisePlaza,
  ...enterpriseExport,
  ...enterprisePayment,
}
import sharedCredit from './sharedCredit'
import invitations from './invitations'
