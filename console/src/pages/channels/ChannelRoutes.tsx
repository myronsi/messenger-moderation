import { useParams } from 'react-router-dom';
import { CHANNELS_PATH, channelPath } from '@/shared/config/routes';
import { ChannelPage } from './ChannelPage';
import { ChannelsPage } from './ChannelsPage';

export function ChannelsRoute() {
  return <ChannelsPage channelHref={channelPath} />;
}

export function ChannelRoute() {
  const { id = '' } = useParams();
  return <ChannelPage key={id} id={id} channelsHref={CHANNELS_PATH} />;
}
